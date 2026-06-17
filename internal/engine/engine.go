package engine

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	g "github.com/anacrolix/generics"
	anaclog "github.com/anacrolix/log"
	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/storage"
	"golang.org/x/time/rate"
)

const (
	speedAlpha      = 0.2
	speedHistoryLen = 120
)

type PieceStatus int

const (
	PsEmpty PieceStatus = iota
	PsPartial
	PsComplete
)

type Snapshot struct {
	Name           string
	TotalBytes     int64
	CompletedBytes int64
	NumPieces      int
	ActivePeers    int
	TotalPeers     int
	Webseeds       int
	DownloadSpeed  float64
	UploadSpeed    float64
	Seeding        bool
	Paused         bool
	Pieces         []PieceStatus
	SpeedHistory   []float64
	UploadHistory  []float64
}

func (s Snapshot) StatusString() string {
	switch {
	case s.Paused:
		return "Paused"
	case s.TotalBytes > 0 && s.CompletedBytes >= s.TotalBytes:
		return "Seeding"
	default:
		return "Downloading"
	}
}

func (s Snapshot) Progress() float64 {
	if s.TotalBytes <= 0 {
		return 0
	}
	return float64(s.CompletedBytes) / float64(s.TotalBytes)
}

type managedTorrent struct {
	id              string
	torrentFile     string
	magnetURI       string
	handle          *torrent.Torrent
	savePath        string
	paused          bool
	prevBytes       int64
	prevTime        time.Time
	smoothedSpeed   float64
	speedHistory    []float64
	prevUpBytes     int64
	smoothedUpSpeed float64
	uploadHistory   []float64
	snap            Snapshot
}

type Engine struct {
	client          *torrent.Client
	pieceCompletion storage.PieceCompletion
	dataDir         string
	mu              sync.Mutex
	torrents        map[string]*managedTorrent
	order           []string
}

type sharedPieceCompletion struct {
	storage.PieceCompletion
}

func (sharedPieceCompletion) Close() error { return nil }

func (e *Engine) newStorage(dir string) storage.ClientImplCloser {
	return storage.NewFileOpts(storage.NewFileClientOpts{
		ClientBaseDir:   dir,
		PieceCompletion: sharedPieceCompletion{e.pieceCompletion},
		UsePartFiles:    g.Some(false),
	})
}

func NewEngine(dataDir string) (*Engine, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}

	pc, err := storage.NewDefaultPieceCompletionForDir(dataDir)
	if err != nil {
		return nil, fmt.Errorf("piece completion db: %w", err)
	}

	cfg := torrent.NewDefaultClientConfig()
	cfg.DataDir = dataDir
	cfg.DefaultStorage = storage.NewFileOpts(storage.NewFileClientOpts{
		ClientBaseDir:   dataDir,
		PieceCompletion: sharedPieceCompletion{pc},
		UsePartFiles:    g.Some(false),
	})
	cfg.Seed = true
	cfg.EstablishedConnsPerTorrent = 50
	cfg.HalfOpenConnsPerTorrent = 25
	cfg.TotalHalfOpenConns = 200
	cfg.TorrentPeersHighWater = 200
	cfg.TorrentPeersLowWater = 50
	cfg.MaxUnverifiedBytes = 512 << 20
	cfg.MaxAllocPeerRequestDataPerConn = 4 << 20
	cfg.PieceHashersPerTorrent = 4
	cfg.DropMutuallyCompletePeers = true
	cfg.UploadRateLimiter = rate.NewLimiter(rate.Limit(4*1024*1024), 1024*1024)
	cfg.WebTransport = &http.Transport{
		MaxIdleConns:        200,
		MaxIdleConnsPerHost: 50,
		MaxConnsPerHost:     50,
		IdleConnTimeout:     120 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
		DialContext: (&net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 60 * time.Second,
		}).DialContext,
	}

	discardLogger := anaclog.NewLogger()
	discardLogger.SetHandlers(anaclog.DiscardHandler)
	cfg.Logger = discardLogger
	cfg.Slogger = slog.New(slog.DiscardHandler)

	client, err := torrent.NewClient(cfg)
	if err != nil {
		pc.Close()
		return nil, err
	}
	return &Engine{
		client:          client,
		pieceCompletion: pc,
		dataDir:         dataDir,
		torrents:        make(map[string]*managedTorrent),
	}, nil
}

func (e *Engine) addAndRegister(t *torrent.Torrent, torrentFile, magnetURI, saveDir, saveName string) (string, error) {
	<-t.GotInfo()

	internalName := t.Info().BestName()
	if saveName != internalName {
		linkPath := filepath.Join(saveDir, internalName)
		targetPath := filepath.Join(saveDir, saveName)
		os.Remove(linkPath)
		os.Symlink(targetPath, linkPath)
	}

	t.DownloadAll()

	id := t.InfoHash().HexString()
	mt := &managedTorrent{
		id:          id,
		torrentFile: torrentFile,
		magnetURI:   magnetURI,
		handle:      t,
		savePath:    filepath.Join(saveDir, saveName),
		prevTime:    time.Now(),
		prevBytes:   t.BytesCompleted(),
	}

	e.mu.Lock()
	if _, exists := e.torrents[id]; !exists {
		e.order = append(e.order, id)
	}
	e.torrents[id] = mt
	e.mu.Unlock()

	return id, nil
}

func (e *Engine) AddTorrent(torrentPath, saveDir, saveName string) (string, error) {
	if err := os.MkdirAll(saveDir, 0o755); err != nil {
		return "", err
	}
	mi, err := metainfo.LoadFromFile(torrentPath)
	if err != nil {
		return "", err
	}
	spec := torrent.TorrentSpecFromMetaInfo(mi)
	spec.Storage = e.newStorage(saveDir)
	t, _, err := e.client.AddTorrentSpec(spec)
	if err != nil {
		return "", err
	}
	return e.addAndRegister(t, torrentPath, "", saveDir, saveName)
}

func (e *Engine) AddMagnet(magnetURI, saveDir, saveName string) (string, error) {
	if err := os.MkdirAll(saveDir, 0o755); err != nil {
		return "", err
	}
	spec, err := torrent.TorrentSpecFromMagnetUri(magnetURI)
	if err != nil {
		return "", err
	}
	spec.Storage = e.newStorage(saveDir)
	t, _, err := e.client.AddTorrentSpec(spec)
	if err != nil {
		return "", err
	}
	return e.addAndRegister(t, "", magnetURI, saveDir, saveName)
}

func (e *Engine) FetchMagnetInfo(magnetURI string) (string, error) {
	spec, err := torrent.TorrentSpecFromMagnetUri(magnetURI)
	if err != nil {
		return "", err
	}
	t, _, err := e.client.AddTorrentSpec(spec)
	if err != nil {
		return "", err
	}
	<-t.GotInfo()
	name := t.Info().BestName()
	t.Drop()
	return name, nil
}

func (e *Engine) RemoveTorrent(id string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if mt, ok := e.torrents[id]; ok {
		mt.handle.Drop()
		delete(e.torrents, id)
		for i, oid := range e.order {
			if oid == id {
				e.order = append(e.order[:i], e.order[i+1:]...)
				break
			}
		}
	}
}

func (e *Engine) PauseTorrent(id string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if mt, ok := e.torrents[id]; ok {
		mt.handle.DisallowDataDownload()
		mt.paused = true
	}
}

func (e *Engine) ResumeTorrent(id string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if mt, ok := e.torrents[id]; ok {
		mt.handle.AllowDataDownload()
		mt.handle.DownloadAll()
		mt.paused = false
	}
}

func (e *Engine) PollAll() {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := time.Now()
	for _, mt := range e.torrents {
		mt.snap = pollOne(mt, now)
	}
}

func (e *Engine) OrderedSnapshots() []Snapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	snaps := make([]Snapshot, 0, len(e.order))
	for _, id := range e.order {
		if mt, ok := e.torrents[id]; ok {
			snaps = append(snaps, mt.snap)
		}
	}
	return snaps
}

func (e *Engine) OrderedIDs() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]string, len(e.order))
	copy(out, e.order)
	return out
}

func (e *Engine) GetSnapshot(id string) (Snapshot, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if mt, ok := e.torrents[id]; ok {
		return mt.snap, true
	}
	return Snapshot{}, false
}

func (e *Engine) GetSavePath(id string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if mt, ok := e.torrents[id]; ok {
		return mt.savePath
	}
	return ""
}

func (e *Engine) Shutdown() {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, mt := range e.torrents {
		mt.handle.Drop()
	}
	e.client.Close()
	e.pieceCompletion.Close()
}

func ParseTorrentDefaults(torrentPath string) (name, dir string) {
	dir, _ = os.Getwd()
	name = filepath.Base(torrentPath)
	mi, err := metainfo.LoadFromFile(torrentPath)
	if err == nil {
		info, err := mi.UnmarshalInfo()
		if err == nil && info.BestName() != "" {
			name = info.BestName()
		}
	}
	return
}

type persistEntry struct {
	TorrentFile string `json:"torrent_file"`
	MagnetURI   string `json:"magnet_uri,omitempty"`
	SaveDir     string `json:"save_dir"`
	SaveName    string `json:"save_name"`
	Paused      bool   `json:"paused"`
}

func (e *Engine) stateFilePath() string {
	return filepath.Join(e.dataDir, "state.json")
}

func (e *Engine) SaveState() error {
	e.mu.Lock()
	entries := make([]persistEntry, 0, len(e.order))
	for _, id := range e.order {
		if mt, ok := e.torrents[id]; ok {
			entries = append(entries, persistEntry{
				TorrentFile: mt.torrentFile,
				MagnetURI:   mt.magnetURI,
				SaveDir:     filepath.Dir(mt.savePath),
				SaveName:    filepath.Base(mt.savePath),
				Paused:      mt.paused,
			})
		}
	}
	e.mu.Unlock()

	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(e.stateFilePath(), data, 0o644)
}

func (e *Engine) RestoreAll() []string {
	data, err := os.ReadFile(e.stateFilePath())
	if err != nil {
		return nil
	}
	var entries []persistEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil
	}

	var restored []string
	for _, entry := range entries {
		var id string
		var err error
		if entry.MagnetURI != "" {
			id, err = e.AddMagnet(entry.MagnetURI, entry.SaveDir, entry.SaveName)
		} else {
			if _, serr := os.Stat(entry.TorrentFile); serr != nil {
				continue
			}
			id, err = e.AddTorrent(entry.TorrentFile, entry.SaveDir, entry.SaveName)
		}
		if err != nil {
			continue
		}
		if entry.Paused {
			e.PauseTorrent(id)
		}
		restored = append(restored, id)
	}
	return restored
}

func pollOne(mt *managedTorrent, now time.Time) Snapshot {
	t := mt.handle
	stats := t.Stats()
	info := t.Info()

	snap := Snapshot{
		Name:           t.Name(),
		CompletedBytes: t.BytesCompleted(),
		ActivePeers:    stats.ActivePeers,
		TotalPeers:     stats.TotalPeers,
		Webseeds:       len(t.WebseedPeerConns()),
		Seeding:        t.Seeding(),
		Paused:         mt.paused,
	}

	if info != nil {
		snap.TotalBytes = t.Length()
		snap.NumPieces = t.NumPieces()
		snap.Pieces = make([]PieceStatus, snap.NumPieces)
		for i := 0; i < snap.NumPieces; i++ {
			ps := t.PieceState(i)
			if ps.Complete {
				snap.Pieces[i] = PsComplete
			} else if ps.Partial {
				snap.Pieces[i] = PsPartial
			}
		}
	}

	currentBytes := t.BytesCompleted()
	currentUpBytes := stats.ConnStats.BytesWrittenData.Int64()
	complete := snap.TotalBytes > 0 && currentBytes >= snap.TotalBytes
	elapsed := now.Sub(mt.prevTime).Seconds()

	if snap.Paused || complete {
		mt.smoothedSpeed = 0
	} else if elapsed > 0 {
		rawSpeed := float64(currentBytes-mt.prevBytes) / elapsed
		if mt.smoothedSpeed == 0 {
			mt.smoothedSpeed = rawSpeed
		} else {
			mt.smoothedSpeed = speedAlpha*rawSpeed + (1-speedAlpha)*mt.smoothedSpeed
		}
	}
	snap.DownloadSpeed = mt.smoothedSpeed

	if snap.Paused {
		mt.smoothedUpSpeed = 0
	} else if elapsed > 0 {
		rawUp := float64(currentUpBytes-mt.prevUpBytes) / elapsed
		if rawUp < 0 {
			rawUp = 0
		}
		if mt.smoothedUpSpeed == 0 {
			mt.smoothedUpSpeed = rawUp
		} else {
			mt.smoothedUpSpeed = speedAlpha*rawUp + (1-speedAlpha)*mt.smoothedUpSpeed
		}
	}
	snap.UploadSpeed = mt.smoothedUpSpeed

	mt.speedHistory = append(mt.speedHistory, mt.smoothedSpeed)
	if len(mt.speedHistory) > speedHistoryLen {
		mt.speedHistory = mt.speedHistory[len(mt.speedHistory)-speedHistoryLen:]
	}
	snap.SpeedHistory = make([]float64, len(mt.speedHistory))
	copy(snap.SpeedHistory, mt.speedHistory)

	mt.uploadHistory = append(mt.uploadHistory, mt.smoothedUpSpeed)
	if len(mt.uploadHistory) > speedHistoryLen {
		mt.uploadHistory = mt.uploadHistory[len(mt.uploadHistory)-speedHistoryLen:]
	}
	snap.UploadHistory = make([]float64, len(mt.uploadHistory))
	copy(snap.UploadHistory, mt.uploadHistory)

	mt.prevBytes = currentBytes
	mt.prevUpBytes = currentUpBytes
	mt.prevTime = now

	return snap
}

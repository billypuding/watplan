package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/billypuding/watplan/internal/durable"
	"github.com/billypuding/watplan/internal/model"
)

type Store struct {
	dir         string
	mu          sync.RWMutex
	mirror      durable.Mirror
	remotePlans int
	onSave      []func(string, model.Plan)
	hookMu      sync.Mutex
	publish     func(string, []byte)
}

func (s *Store) OnSave(fn func(id string, plan model.Plan)) {
	s.hookMu.Lock()
	s.onSave = append(s.onSave, fn)
	s.hookMu.Unlock()
}

func (s *Store) notify(id string, plan model.Plan) {
	s.hookMu.Lock()
	hooks := append([]func(string, model.Plan){}, s.onSave...)
	s.hookMu.Unlock()
	for _, fn := range hooks {
		fn(id, plan)
	}
}

const (
	planPrefix    = "plan"
	historyPrefix = "history"
	metaPrefix    = "meta"
)

func (s *Store) RemotePlans() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.remotePlans
}

func (s *Store) SetPublisher(fn func(id string, data []byte)) {
	s.mu.Lock()
	s.publish = fn
	s.mu.Unlock()
}

func (s *Store) PlanIDs() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil
	}
	var ids []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".history.json") {
			continue
		}
		ids = append(ids, strings.TrimSuffix(name, ".json"))
	}
	return ids
}

func (s *Store) SetMirror(m durable.Mirror) {
	s.mu.Lock()
	s.mirror = m
	s.mu.Unlock()
}

func (s *Store) Restore(m durable.Mirror) (restored, uploaded int, err error) {
	remote, err := m.All(planPrefix + "/")
	if err != nil {
		return 0, 0, err
	}
	s.mu.Lock()
	s.remotePlans = len(remote)
	s.mu.Unlock()
	seen := map[string]bool{}
	for key, data := range remote {
		id := durable.TrimKey(planPrefix, key)
		seen[id] = true
		var incoming model.Plan
		if json.Unmarshal(data, &incoming) != nil {
			continue
		}
		local, lerr := s.Load(id)
		if lerr == nil && local.FetchedAt >= incoming.FetchedAt {
			continue
		}
		if err := s.writeFile(s.path(id), data); err != nil {
			return restored, uploaded, err
		}
		restored++
	}

	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return restored, uploaded, err
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".history.json") {
			continue
		}
		id := strings.TrimSuffix(name, ".json")
		if seen[id] {
			continue
		}
		data, err := s.Raw(id)
		if err != nil {
			continue
		}
		if err := m.Put(durable.Keyed(planPrefix, id), data); err != nil {
			return restored, uploaded, err
		}
		uploaded++
	}

	metas, err := m.All(metaPrefix + "/")
	if err != nil {
		return restored, uploaded, err
	}
	for key, data := range metas {
		path := s.metaPath(durable.TrimKey(metaPrefix, key))
		if _, err := os.Stat(path); err == nil {
			continue
		}
		if err := s.writeFile(path, data); err != nil {
			return restored, uploaded, err
		}
	}

	histories, err := m.All(historyPrefix + "/")
	if err != nil {
		return restored, uploaded, err
	}
	for key, data := range histories {
		id := durable.TrimKey(historyPrefix, key)
		if err := s.writeFile(s.historyPath(id), data); err != nil {
			return restored, uploaded, err
		}
	}
	return restored, uploaded, nil
}

func (s *Store) writeFile(path string, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *Store) mirrorPut(key string, data []byte) {
	if s.mirror != nil {
		_ = s.mirror.Put(key, data)
	}
}

func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

func (s *Store) Raw(id string) ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return os.ReadFile(s.path(id))
}

func (s *Store) Load(id string) (model.Plan, error) {
	data, err := s.Raw(id)
	if err != nil {
		return model.Plan{}, err
	}

	var plan model.Plan
	if err := json.Unmarshal(data, &plan); err != nil {
		return model.Plan{}, err
	}
	return plan, nil
}

func (s *Store) Save(id string, plan model.Plan) error {
	data, err := json.Marshal(plan)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tmp := s.path(id) + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path(id)); err != nil {
		return err
	}
	s.mirrorPut(durable.Keyed(planPrefix, id), data)
	if s.publish != nil {
		s.publish(id, data)
	}
	go s.notify(id, plan)
	return nil
}

func (s *Store) History(id string) ([]model.Change, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.readHistory(id)
}

func (s *Store) readHistory(id string) ([]model.Change, error) {
	data, err := os.ReadFile(s.historyPath(id))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list []model.Change
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Store) AddHistory(id string, change model.Change, keep int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.readHistory(id)
	if err != nil {
		list = nil
	}
	list = append([]model.Change{change}, list...)
	if keep > 0 && len(list) > keep {
		list = list[:keep]
	}
	return s.writeHistoryLocked(id, list)
}

func (s *Store) DropHistory(id string, drop func(model.Change) bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.readHistory(id)
	if err != nil {
		return nil
	}
	kept := list[:0]
	for _, c := range list {
		if !drop(c) {
			kept = append(kept, c)
		}
	}
	if len(kept) == len(list) {
		return nil
	}
	return s.writeHistoryLocked(id, kept)
}

func (s *Store) writeHistoryLocked(id string, list []model.Change) error {
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	tmp := s.historyPath(id) + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.historyPath(id)); err != nil {
		return err
	}
	s.mirrorPut(durable.Keyed(historyPrefix, id), data)
	return nil
}

func (s *Store) historyPath(id string) string {
	return filepath.Join(s.dir, id+".history.json")
}

func (s *Store) path(id string) string {
	return filepath.Join(s.dir, id+".json")
}

func (s *Store) metaPath(name string) string {
	return filepath.Join(s.dir, name+".meta")
}

func (s *Store) SaveMeta(name string, data []byte) error {
	if err := s.writeFile(s.metaPath(name), data); err != nil {
		return err
	}
	s.mirrorPut(durable.Keyed(metaPrefix, name), data)
	return nil
}

func (s *Store) LoadMeta(name string) ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return os.ReadFile(s.metaPath(name))
}

func (s *Store) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() && strings.HasSuffix(name, ".json") && !strings.HasSuffix(name, ".history.json") {
			n++
		}
	}
	return n
}

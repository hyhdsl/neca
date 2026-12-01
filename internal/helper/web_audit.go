// 本文件实现 Web 审计的 root-only 追加存储与哈希链。
//
// 设计边界：Web 只能通过 helper 追加；每行包含 prevHash/hash，
// head sidecar 记录最后 hash/sequence，启动和追加前校验链，拒绝被删改的文件。
package helper

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hyhdsl/neca/internal/audit"
)

const (
	webAuditSchema  = 1
	webAuditGenesis = "0000000000000000000000000000000000000000000000000000000000000000"
)

// webAuditRecord 是 chain 中的一行；event 保持统一审计结构。
type webAuditRecord struct {
	Schema   int         `json:"schema"`
	Sequence uint64      `json:"sequence"`
	PrevHash string      `json:"prevHash"`
	Hash     string      `json:"hash"`
	Event    audit.Event `json:"event"`
}

// webAuditHead 是周期头部 sidecar，用于检测尾部删除/改写。
type webAuditHead struct {
	Schema    int    `json:"schema"`
	Sequence  uint64 `json:"sequence"`
	Hash      string `json:"hash"`
	UpdatedAt string `json:"updatedAt"`
}

type webAuditStore struct {
	path     string
	headPath string
	maxBytes int64
	keep     int

	mu       sync.Mutex
	file     *os.File
	seq      uint64
	hash     string
	lastSize int64
}

func newWebAuditStore(path string, maxBytes int64, keep int) (*webAuditStore, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, errors.New("Web 审计路径为空")
	}
	if maxBytes <= 0 {
		maxBytes = 10 << 20
	}
	if keep <= 0 {
		keep = 5
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("创建 Web 审计目录: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return nil, fmt.Errorf("设置 Web 审计目录权限: %w", err)
	}
	store := &webAuditStore{path: path, headPath: path + ".head.json", maxBytes: maxBytes, keep: keep}
	if err := store.prepareLegacy(); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o600)
	if err != nil {
		return nil, fmt.Errorf("打开 Web 审计文件: %w", err)
	}
	if err := file.Chmod(0o600); err != nil {
		file.Close()
		return nil, fmt.Errorf("设置 Web 审计文件权限: %w", err)
	}
	store.file = file
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("读取 Web 审计文件状态: %w", err)
	}
	store.lastSize = info.Size()
	if info.Size() > 0 {
		seq, hash, err := verifyWebAuditFile(path)
		if err != nil {
			file.Close()
			return nil, err
		}
		head, err := readWebAuditHead(store.headPath)
		if err != nil {
			file.Close()
			if errors.Is(err, os.ErrNotExist) {
				return nil, errors.New("Web 审计 head 缺失，拒绝继续写入")
			}
			return nil, err
		}
		if head.Schema != webAuditSchema || head.Sequence != seq || head.Hash != hash {
			file.Close()
			return nil, errors.New("Web 审计 head 与日志尾部不一致，拒绝继续写入")
		}
		store.seq, store.hash = seq, hash
		return store, nil
	}
	head, err := readWebAuditHead(store.headPath)
	if err == nil {
		if head.Schema != webAuditSchema || head.Sequence != 0 || head.Hash != webAuditGenesis {
			file.Close()
			return nil, errors.New("Web 审计日志为空但 head 非空，拒绝继续写入")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		file.Close()
		return nil, err
	} else if err := writeWebAuditHead(store.headPath, 0, webAuditGenesis); err != nil {
		file.Close()
		return nil, err
	}
	store.seq, store.hash = 0, webAuditGenesis
	return store, nil
}

func (s *webAuditStore) prepareLegacy() error {
	dir := filepath.Dir(s.path)
	legacy := filepath.Join(dir, "web-audit.log")
	if filepath.Clean(legacy) == filepath.Clean(s.path) {
		return nil
	}
	if _, err := os.Stat(legacy); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	dest := legacy + ".legacy-" + time.Now().UTC().Format("20060102T150405")
	for i := 1; ; i++ {
		if _, err := os.Stat(dest); errors.Is(err, os.ErrNotExist) {
			break
		}
		dest = fmt.Sprintf("%s.%d", legacy+".legacy-"+time.Now().UTC().Format("20060102T150405"), i)
	}
	if err := os.Rename(legacy, dest); err != nil {
		return fmt.Errorf("迁移旧 Web 审计日志: %w", err)
	}
	_ = os.Chmod(dest, 0o600)
	return nil
}

func (s *webAuditStore) Append(event audit.Event) error {
	if event.Schema != audit.SchemaVersion || strings.TrimSpace(event.Service) != "web" || strings.TrimSpace(event.Event) == "" {
		return errors.New("Web 审计事件格式非法")
	}
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	info, err := s.file.Stat()
	if err != nil {
		return err
	}
	if info.Size() < s.lastSize {
		return errors.New("Web 审计文件被外部截断，拒绝继续写入")
	}
	if info.Size() > 0 && info.Size()+int64(len(data)+256) > s.maxBytes {
		if err := s.rotateLocked(); err != nil {
			return err
		}
	}
	seq := s.seq + 1
	hash := webAuditHash(s.hash, seq, data)
	record := webAuditRecord{Schema: webAuditSchema, Sequence: seq, PrevHash: s.hash, Hash: hash, Event: event}
	line, err := json.Marshal(record)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	if _, err := s.file.Write(line); err != nil {
		return err
	}
	if err := s.file.Sync(); err != nil {
		return err
	}
	finalInfo, err := s.file.Stat()
	if err != nil {
		return err
	}
	s.lastSize = finalInfo.Size()
	s.seq, s.hash = seq, hash
	if err := writeWebAuditHead(s.headPath, seq, hash); err != nil {
		return err
	}
	return nil
}

func (s *webAuditStore) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.file == nil {
		return nil
	}
	err := s.file.Close()
	s.file = nil
	return err
}

func (s *webAuditStore) rotateLocked() error {
	if err := s.file.Close(); err != nil {
		return err
	}
	if err := shiftWebAuditBackups(s.path, s.keep); err != nil {
		return err
	}
	if err := shiftWebAuditBackups(s.headPath, s.keep); err != nil {
		return err
	}
	file, err := os.OpenFile(s.path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if err := file.Chmod(0o600); err != nil {
		file.Close()
		return err
	}
	s.file = file
	s.seq, s.hash = 0, webAuditGenesis
	s.lastSize = 0
	return writeWebAuditHead(s.headPath, 0, webAuditGenesis)
}

func shiftWebAuditBackups(path string, keep int) error {
	if keep <= 0 {
		return nil
	}
	_ = os.Remove(path + "." + strconv.Itoa(keep))
	for i := keep - 1; i >= 1; i-- {
		src := path + "." + strconv.Itoa(i)
		dst := path + "." + strconv.Itoa(i+1)
		if _, err := os.Stat(src); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return err
		}
		if err := os.Rename(src, dst); err != nil {
			return err
		}
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return os.Rename(path, path+".1")
}

func verifyWebAuditFile(path string) (uint64, string, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0, webAuditGenesis, nil
	}
	if err != nil {
		return 0, "", err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64<<10), 1<<20)
	prev := webAuditGenesis
	var seq uint64
	for scanner.Scan() {
		var record webAuditRecord
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			return 0, "", fmt.Errorf("解析 Web 审计行 %d: %w", seq+1, err)
		}
		if record.Schema != webAuditSchema || record.Sequence != seq+1 || record.PrevHash != prev {
			return 0, "", fmt.Errorf("Web 审计链在第 %d 行断裂", seq+1)
		}
		data, err := json.Marshal(record.Event)
		if err != nil {
			return 0, "", err
		}
		if record.Hash != webAuditHash(prev, record.Sequence, data) {
			return 0, "", fmt.Errorf("Web 审计第 %d 行 hash 不匹配", seq+1)
		}
		prev = record.Hash
		seq = record.Sequence
	}
	if err := scanner.Err(); err != nil {
		return 0, "", err
	}
	return seq, prev, nil
}

func webAuditHash(prev string, seq uint64, data []byte) string {
	h := sha256.New()
	h.Write([]byte(prev))
	h.Write([]byte{'\n'})
	h.Write([]byte(strconv.FormatUint(seq, 10)))
	h.Write([]byte{'\n'})
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

func readWebAuditHead(path string) (webAuditHead, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return webAuditHead{}, err
	}
	var head webAuditHead
	if err := json.Unmarshal(data, &head); err != nil {
		return webAuditHead{}, fmt.Errorf("解析 Web 审计 head: %w", err)
	}
	return head, nil
}

func writeWebAuditHead(path string, seq uint64, hash string) error {
	head := webAuditHead{Schema: webAuditSchema, Sequence: seq, Hash: hash, UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano)}
	data, err := json.Marshal(head)
	if err != nil {
		return err
	}
	tmp := path + ".tmp-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	file, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.Write(append(data, '\n')); err != nil {
		file.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

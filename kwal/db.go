package kwal

import (
	"errors"
	"io"
	"os"
	"sync"
)

type Database struct {
	index map[string]indexEntry
	log   *os.File
	codec Codec
	mutex sync.RWMutex
} //Append-Only-Log entry: 12 bytes: checksum(4)/flags(1)/operation(1)/keylength(2)/vallength(4)

type indexEntry struct {
	offset int64
	size   uint32
}

type record struct {
	key       string
	operation operation
	vOffset   int64
	vSize     uint32
}

// This thing is an enum.
type operation uint8

const (
	opInvalid operation = iota
	opInsert
	opDelete
)

var (
	ErrFileFormat     = errors.New("unknown file format")
	ErrOperation      = errors.New("unknown operation")
	ErrOffsetMismatch = errors.New("weird offset")
	ErrInvalidKey     = errors.New("key not found")
)

func Open(path string, html bool) (*Database, error) {
	file, err := os.OpenFile(path, os.O_APPEND|os.O_RDWR|os.O_CREATE, 0600)
	//last number is octal permissions, it means owner can read and write, no one else can do shit.
	if err != nil {
		return nil, err
	}

	//close the file if there is an error
	success := false
	defer func() {
		if !success {
			file.Close()
		}
	}()

	//Create a new file if it didn't find one
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() == 0 {
		var codec Codec
		if html {
			codec = HtmlCodec{}
		} else {
			codec = BinaryCodec{}
		}
		err = codec.initFile(file)
		if err != nil {
			return nil, err
		}
		success = true
		return &Database{index: make(map[string]indexEntry), codec: codec, log: file}, nil
	}

	var codec Codec
	buff := make([]byte, 16)
	_, err = file.ReadAt(buff, 0)
	if err != nil {
		return nil, err

	}
	switch string(buff) {
	case "KLOGBNRYFILEV001":
		codec = BinaryCodec{}
	case "<!--KLOG:V001-->":
		codec = HtmlCodec{}
	default:
		return nil, ErrFileFormat
	}

	index := make(map[string]indexEntry)
	offset := codec.firstOffset()

	for offset < info.Size() {
		rec, next, err := codec.decode(file, offset)
		if errors.Is(err, io.ErrUnexpectedEOF) {
			err = file.Truncate(offset)
			if err != nil {
				return nil, err
			}
			err = file.Sync()
			if err != nil {
				return nil, err
			}
			break
		}
		if err != nil {
			return nil, err
		}
		if next <= offset || next > info.Size() {
			return nil, ErrOffsetMismatch
		}
		switch rec.operation {
		case opInsert:
			index[rec.key] = indexEntry{
				offset: rec.vOffset,
				size:   rec.vSize,
			}
		case opDelete:
			delete(index, rec.key)
		default:
			return nil, ErrOperation
		}
		offset = next
	}

	success = true
	return &Database{index: index, log: file, codec: codec}, nil
}

func (db *Database) Put(key string, value []byte) error {
	db.mutex.Lock()
	defer db.mutex.Unlock()

	offset, err := db.codec.encode(db.log, key, value, 1, 0)
	if err != nil {
		return err
	}
	err = db.log.Sync()
	if err != nil {
		return err
	}
	db.index[key] = indexEntry{offset: offset, size: uint32(len(value))}
	return nil
}

func (db *Database) Get(key string) ([]byte, error) {
	db.mutex.RLock()
	defer db.mutex.RUnlock()
	entry, exists := db.index[key]
	if !exists {
		return nil, ErrInvalidKey
	}
	return db.codec.getValue(db.log, entry)
}

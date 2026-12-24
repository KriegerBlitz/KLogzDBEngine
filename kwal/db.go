package kwal

import (
	"errors"
	"io"
	"os"
	"sync"
	"time"
)

type Database struct {
	index    map[string]indexEntry
	log      *os.File
	codec    Codec
	mutex    sync.RWMutex
	position int64 //0 initialized at birth
}

type indexEntry struct {
	offset int64
	size   uint32
}

type record struct {
	key       string
	operation operation
	vOffset   int64
	vSize     uint32
	parent    int64
	timestamp int64
}

// This thing is an enum.
type operation uint8

const (
	opInvalid operation = iota
	opInsert
	opDelete
	opUpdate
)

var (
	ErrFileFormat     = errors.New("unknown file format")
	ErrOperation      = errors.New("unknown operation")
	ErrOffsetMismatch = errors.New("weird offset")
	ErrInvalidKey     = errors.New("key not found")
	ErrInvalidParent  = errors.New("invalid parent")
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
	case magic:
		codec = BinaryCodec{}
	case htmlmagic:
		codec = HtmlCodec{}
	default:
		return nil, ErrFileFormat
	}

	index := make(map[string]indexEntry)
	offset := codec.firstOffset()
	par := int64(0)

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

		if rec.parent >= offset || rec.parent < 0 {
			return nil, ErrInvalidParent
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
		case opUpdate: //Do nothing
		default:
			return nil, ErrOperation
		}
		par = offset
		offset = next
	}

	success = true
	return &Database{index: index, log: file, codec: codec, position: par}, nil
}

func (db *Database) Put(key string, value []byte) error {
	db.mutex.Lock()
	defer db.mutex.Unlock()

	offset, pos, err := db.codec.encode(db.log, key, value, opInsert, 0, db.position, time.Now().UnixNano())
	if err != nil {
		return err
	}
	err = db.log.Sync()
	if err != nil {
		return err
	}
	db.position = pos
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

func (db *Database) Del(key string) error {
	db.mutex.Lock()
	defer db.mutex.Unlock()
	_, exists := db.index[key]
	if !exists {
		return ErrInvalidKey
	}
	_, pos, err := db.codec.encode(db.log, key, nil, opDelete, 0, db.position, time.Now().UnixNano())
	if err != nil {
		return err
	}
	err = db.log.Sync()
	if err != nil {
		return err
	}
	delete(db.index, key)
	db.position = pos
	return nil
}

func (db *Database) Close() error {
	db.mutex.Lock()
	defer db.mutex.Unlock()
	return db.log.Close()
}

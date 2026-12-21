package kwal

import "os"

type Codec interface {
	encode() ([]byte, error)
	decode(file *os.File, offset int64) (record, int64, error)
}

type HtmlCodec struct{}

func (h HtmlCodec) encode() ([]byte, error) {
	//TODO implement me
	panic("implement me")
}

func (h HtmlCodec) decode(file *os.File, offset int64) (record, int64, error) {
	//TODO implement me
	panic("implement me")
}

type BinaryCodec struct{}

func (b BinaryCodec) encode() ([]byte, error) {
	//TODO implement me
	panic("implement me")
}

func (b BinaryCodec) decode(file *os.File, offset int64) (record, int64, error) {
	//TODO implement me
	panic("implement me")
}

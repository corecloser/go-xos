//go:build windows

package xos

import (
	"errors"
	"os"
	"reflect"
	"unsafe"
)

var errAppendMark = errors.New("xos: os.File has no appendMode field to set")

// markAppend sets the mark os.OpenFile sets on a file opened with O_APPEND
// and os.NewFile cannot: WriteAt then refuses, as it does on a file os
// opened. The field is os's own, found by name; a Go release that moves it
// fails here and in the package's test before it reaches a consumer.
func markAppend(file *os.File) error {
	outer := reflect.ValueOf(file).Elem()
	if outer.NumField() != 1 || outer.Field(0).Kind() != reflect.Pointer || outer.Field(0).IsNil() {
		return errAppendMark
	}

	field := outer.Field(0).Elem().FieldByName("appendMode")
	if !field.IsValid() || field.Kind() != reflect.Bool {
		return errAppendMark
	}

	// #nosec G103 -- the field's own address, written as the bool it is
	reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem().SetBool(true)

	return nil
}

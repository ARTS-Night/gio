// SPDX-License-Identifier: Unlicense OR MIT

//go:build ((linux && !android) || freebsd || openbsd) && !nox11

// File drops over the XDND protocol, version 5.

package app

/*
#include <X11/Xlib.h>
#include <X11/Xatom.h>
*/
import "C"

import (
	"unsafe"

	"gioui.org/f32"
)

const xdndVersion = 5

type x11Drop struct {
	aware, enter, position, status, leave, drop, finished C.Atom
	selection, typeList, actionCopy, uriList, property    C.Atom

	// source is the window dragging over us, or 0.
	source C.Window
	// accept is set when the source offers files.
	accept bool
	// pos is the last drag position in window pixels.
	pos f32.Point
}

func (w *x11Window) initDrop() {
	d := &w.drop
	for atom, name := range map[*C.Atom]string{
		&d.aware: "XdndAware", &d.enter: "XdndEnter", &d.position: "XdndPosition",
		&d.status: "XdndStatus", &d.leave: "XdndLeave", &d.drop: "XdndDrop",
		&d.finished: "XdndFinished", &d.selection: "XdndSelection", &d.typeList: "XdndTypeList",
		&d.actionCopy: "XdndActionCopy", &d.uriList: uriListMIME, &d.property: "GIO_DROP",
	} {
		*atom = w.atom(name, false)
	}
}

// SetFileDropEnabled announces or withdraws XDND support.
func (w *x11Window) SetFileDropEnabled(enabled bool) {
	if !enabled {
		C.XDeleteProperty(w.x, w.xw, w.drop.aware)
		return
	}
	version := C.long(xdndVersion)
	C.XChangeProperty(w.x, w.xw, w.drop.aware, C.XA_ATOM, 32, C.PropModeReplace, (*C.uchar)(unsafe.Pointer(&version)), 1)
}

// dropMessage handles the XDND client messages and reports whether cevt was one.
func (w *x11Window) dropMessage(cevt *C.XClientMessageEvent) bool {
	d := &w.drop
	data := (*[5]C.long)(unsafe.Pointer(&cevt.data))
	source := C.Window(data[0])
	switch cevt.message_type {
	case d.enter:
		d.source, d.accept = source, false
		if data[1]&1 != 0 {
			// More than three types: they are listed on the source.
			value, n := w.property(source, d.typeList, false)
			if value != nil {
				for _, t := range unsafe.Slice((*C.Atom)(unsafe.Pointer(value)), n) {
					d.accept = d.accept || t == d.uriList
				}
				C.XFree(unsafe.Pointer(value))
			}
		} else {
			for _, t := range data[2:] {
				d.accept = d.accept || C.Atom(t) == d.uriList
			}
		}
	case d.position:
		var accept, action C.long
		if d.accept && source == d.source {
			accept, action = 1, C.long(d.actionCopy)
			// data[2] holds the root window coordinates.
			var x, y C.int
			var child C.Window
			C.XTranslateCoordinates(w.x, C.XDefaultRootWindow(w.x), w.xw,
				C.int(int16(data[2]>>16)), C.int(int16(data[2])), &x, &y, &child)
			d.pos = f32.Pt(float32(x), float32(y))
		}
		w.sendDrop(source, d.status, [5]C.long{C.long(w.xw), accept, 0, 0, action})
	case d.leave:
		d.source = 0
	case d.drop:
		if !d.accept || source != d.source {
			w.sendDrop(source, d.finished, [5]C.long{C.long(w.xw)})
			break
		}
		C.XConvertSelection(w.x, d.selection, d.uriList, d.property, w.xw, C.Time(data[2]))
	default:
		return false
	}
	return true
}

// dropSelection receives the data requested by XdndDrop.
func (w *x11Window) dropSelection(cevt *C.XSelectionEvent) {
	d := &w.drop
	var list []byte
	if cevt.property == d.property {
		if value, n := w.property(w.xw, d.property, true); value != nil {
			list = C.GoBytes(unsafe.Pointer(value), C.int(n))
			C.XFree(unsafe.Pointer(value))
		}
	}
	reply := [5]C.long{C.long(w.xw)}
	if len(list) > 0 {
		reply[1], reply[2] = 1, C.long(d.actionCopy)
		w.ProcessEvent(uriListDrop(d.pos, list))
	}
	if d.source != 0 {
		w.sendDrop(d.source, d.finished, reply)
		d.source = 0
	}
}

// property reads a window property. The caller frees the result.
func (w *x11Window) property(win C.Window, name C.Atom, remove bool) (*C.uchar, int) {
	var (
		kind      C.Atom
		format    C.int
		n, after  C.ulong
		value     *C.uchar
		removeArg C.Bool
	)
	if remove {
		removeArg = C.True
	}
	if C.XGetWindowProperty(w.x, win, name, 0, maxURIList/4, removeArg, C.AnyPropertyType,
		&kind, &format, &n, &after, &value) != C.Success {
		return nil, 0
	}
	return value, int(n)
}

func (w *x11Window) sendDrop(to C.Window, message C.Atom, data [5]C.long) {
	var xev C.XEvent
	ev := (*C.XClientMessageEvent)(unsafe.Pointer(&xev))
	*ev = C.XClientMessageEvent{
		_type:        C.ClientMessage,
		display:      w.x,
		window:       to,
		message_type: message,
		format:       32,
	}
	*(*[5]C.long)(unsafe.Pointer(&ev.data)) = data
	C.XSendEvent(w.x, to, C.False, C.NoEventMask, &xev)
}

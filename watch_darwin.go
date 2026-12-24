package main

import "golang.org/x/sys/unix"

// watchDir reports changes to what dir holds, such as a list written into
// it, on the returned channel. It returns nil if dir can't be watched.
func watchDir(dir string) <-chan struct{} {
	fd, err := unix.Open(dir, unix.O_EVTONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil
	}
	kq, err := unix.Kqueue()
	if err != nil {
		unix.Close(fd)
		return nil
	}
	// EV_CLEAR: one event for each burst of writes, not one that stays set.
	watch := []unix.Kevent_t{{Ident: uint64(fd), Filter: unix.EVFILT_VNODE, Flags: unix.EV_ADD | unix.EV_CLEAR, Fflags: unix.NOTE_WRITE}}
	if _, err := unix.Kevent(kq, watch, nil, nil); err != nil {
		unix.Close(kq)
		unix.Close(fd)
		return nil
	}
	changes := make(chan struct{}, 1)
	go func() {
		events := make([]unix.Kevent_t, 1)
		for {
			n, err := unix.Kevent(kq, nil, events, nil)
			if err != nil && err != unix.EINTR {
				return
			}
			if n > 0 {
				select {
				case changes <- struct{}{}:
				default: // one is waiting to be read already
				}
			}
		}
	}()
	return changes
}

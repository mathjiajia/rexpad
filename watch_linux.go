package main

import "golang.org/x/sys/unix"

// watchDir reports changes to what dir holds, such as a list written into
// it, on the returned channel. It returns nil if dir can't be watched.
func watchDir(dir string) <-chan struct{} {
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC)
	if err != nil {
		return nil
	}
	if _, err := unix.InotifyAddWatch(fd, dir, unix.IN_MOVED_TO|unix.IN_CLOSE_WRITE|unix.IN_DELETE); err != nil {
		unix.Close(fd)
		return nil
	}
	changes := make(chan struct{}, 1)
	go func() {
		buf := make([]byte, 4096) // the events themselves don't matter
		for {
			n, err := unix.Read(fd, buf)
			if err == unix.EINTR {
				continue
			}
			if err != nil || n <= 0 {
				return
			}
			select {
			case changes <- struct{}{}:
			default: // one is waiting to be read already
			}
		}
	}()
	return changes
}

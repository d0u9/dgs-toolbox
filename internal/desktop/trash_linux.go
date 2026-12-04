package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"golang.org/x/sys/unix"
)

func freedesktopTrash(path, dataHome string) (string, string, error) {
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return "", "", err
	}
	homeVolume, err := mountPoint(nearestDirectory(dataHome))
	if err != nil {
		return "", "", err
	}
	volume, err := mountPoint(parent)
	if err != nil {
		return "", "", err
	}
	if volume == homeVolume {
		return filepath.Join(dataHome, "Trash"), path, nil
	}
	uid := os.Geteuid()
	topTrash, err := privateVolumeTrash(volume, uid)
	if err != nil {
		return "", "", err
	}
	for _, folder := range []string{"files", "info"} {
		if err := privateTrashDirectory(filepath.Join(topTrash, folder), uid); err != nil {
			return "", "", err
		}
	}
	relative, err := filepath.Rel(volume, filepath.Join(parent, filepath.Base(path)))
	return topTrash, relative, err
}

func nearestDirectory(path string) string {
	for {
		if _, err := os.Stat(path); err == nil {
			return path
		}
		parent := filepath.Dir(path)
		if parent == path {
			return path
		}
		path = parent
	}
}

func mountPoint(path string) (string, error) {
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	var stat unix.Statx_t
	if err := unix.Statx(unix.AT_FDCWD, path, 0, unix.STATX_MNT_ID, &stat); err != nil || stat.Mask&unix.STATX_MNT_ID == 0 {
		return mountPointByDevice(path)
	}
	id := stat.Mnt_id
	for parent := filepath.Dir(path); parent != path; parent = filepath.Dir(path) {
		if err := unix.Statx(unix.AT_FDCWD, parent, 0, unix.STATX_MNT_ID, &stat); err != nil {
			return "", err
		}
		if stat.Mnt_id != id {
			break
		}
		path = parent
	}
	return path, nil
}

func mountPointByDevice(path string) (string, error) {
	var stat unix.Stat_t
	if err := unix.Stat(path, &stat); err != nil {
		return "", err
	}
	device := stat.Dev
	for parent := filepath.Dir(path); parent != path; parent = filepath.Dir(path) {
		if err := unix.Stat(parent, &stat); err != nil {
			return "", err
		}
		if stat.Dev != device {
			break
		}
		path = parent
	}
	return path, nil
}

func privateVolumeTrash(volume string, uid int) (string, error) {
	user := strconv.Itoa(uid)
	shared := filepath.Join(volume, ".Trash")
	if info, err := os.Lstat(shared); err == nil && info.IsDir() && info.Mode()&os.ModeSticky != 0 {
		path := filepath.Join(shared, user)
		if err := privateTrashDirectory(path, uid); err == nil {
			return path, nil
		}
	}
	path := filepath.Join(volume, ".Trash-"+user)
	return path, privateTrashDirectory(path, uid)
}

func privateTrashDirectory(path string, uid int) error {
	if err := os.Mkdir(path, 0o700); err != nil && !os.IsExist(err) {
		return err
	}
	var info unix.Stat_t
	if err := unix.Lstat(path, &info); err != nil {
		return err
	}
	if info.Mode&unix.S_IFMT != unix.S_IFDIR || info.Uid != uint32(uid) || info.Mode&0o022 != 0 {
		return fmt.Errorf("unsafe Trash directory: %s", path)
	}
	return nil
}

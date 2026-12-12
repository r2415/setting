package installer

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func safeJoin(absDest, entry string) (string, error) {
	cleaned := filepath.Clean(filepath.FromSlash(entry))
	if filepath.IsAbs(cleaned) || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("archive entry escapes destination: %q", entry)
	}
	target := filepath.Join(absDest, cleaned)
	rel, err := filepath.Rel(absDest, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("archive entry escapes destination: %q", entry)
	}
	return target, nil
}

// Extract unpacks a zip or tar.gz archive into dest while rejecting path traversal entries.
func Extract(archive, kind, dest string) error {
	absDest, err := filepath.Abs(dest)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(absDest, 0o755); err != nil {
		return err
	}

	switch kind {
	case "zip":
		return extractZip(archive, absDest)
	case "tar.gz":
		return extractTarGz(archive, absDest)
	default:
		return fmt.Errorf("unsupported archive type %q", kind)
	}
}

func extractZip(archive, absDest string) error {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer zr.Close()

	for _, f := range zr.File {
		target, err := safeJoin(absDest, f.Name)
		if err != nil {
			return err
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		mode := f.Mode().Perm()
		if mode == 0 {
			mode = 0o644
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
		if err != nil {
			rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, rc)
		closeErr := out.Close()
		rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func extractTarGz(archive, absDest string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()

	gr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gr.Close()

	type pendingLink struct {
		typeflag byte
		target   string
		linkname string
	}
	var links []pendingLink

	tr := tar.NewReader(gr)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		target, err := safeJoin(absDest, hdr.Name)
		if err != nil {
			return err
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(hdr.Mode).Perm()
			if mode == 0 {
				mode = 0o644
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(out, tr)
			closeErr := out.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
		case tar.TypeSymlink:
			linkRel := filepath.FromSlash(hdr.Linkname)
			if strings.HasPrefix(hdr.Linkname, "/") || strings.HasPrefix(hdr.Linkname, `\`) || filepath.IsAbs(linkRel) {
				return fmt.Errorf("symlink escapes destination: %q -> %q", hdr.Name, hdr.Linkname)
			}
			resolved := filepath.Clean(filepath.Join(filepath.Dir(target), linkRel))
			rel, err := filepath.Rel(absDest, resolved)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return fmt.Errorf("symlink escapes destination: %q -> %q", hdr.Name, hdr.Linkname)
			}
			links = append(links, pendingLink{typeflag: hdr.Typeflag, target: target, linkname: linkRel})
		case tar.TypeLink:
			linkTarget, err := safeJoin(absDest, hdr.Linkname)
			if err != nil {
				return err
			}
			links = append(links, pendingLink{typeflag: hdr.Typeflag, target: target, linkname: linkTarget})
		}
	}

	if runtime.GOOS != "windows" {
		for _, l := range links {
			if err := os.MkdirAll(filepath.Dir(l.target), 0o755); err != nil {
				return err
			}
			_ = os.Remove(l.target)
			if l.typeflag == tar.TypeSymlink {
				if err := os.Symlink(l.linkname, l.target); err != nil {
					return err
				}
			} else {
				if err := os.Link(l.linkname, l.target); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

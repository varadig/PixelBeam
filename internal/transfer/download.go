package transfer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"pixelbeam/internal/library"
	"pixelbeam/internal/server"
)

const (
	spare   = 50 << 20
	bufSize = 256 << 10
	window  = 2 * time.Second
)

// permanent marks errors that retrying cannot fix.
type permanent struct{ error }

type job struct {
	q     *Queue
	it    Item
	done  int64
	marks []mark
	last  time.Time
}

type mark struct {
	at    time.Time
	bytes int64
}

type file struct {
	remote library.File
	dest   string
	have   bool
	fresh  bool // nothing was there, so a cancel may remove it
}

func (q *Queue) download(ctx context.Context, it Item) (State, error) {
	if len(it.Game.Files) == 0 {
		return Failed, errors.New("empty game")
	}
	dir, warning, err := q.o.Target(it.Game.System)
	if err != nil {
		return Failed, err
	}
	j := &job{q: q, it: it}
	files := make([]file, len(it.Game.Files))
	var conflict *Conflict
	for i, f := range it.Game.Files {
		name, err := localName(f.Path)
		if err != nil || f.Size < 0 {
			return Failed, errors.Join(errors.New("bad data from the other device"), err)
		}
		files[i] = file{remote: f, dest: filepath.Join(dir, name)}
		info, err := os.Stat(files[i].dest)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return Failed, err
		case info.Size() == f.Size:
			files[i].have = true
		case conflict == nil:
			conflict = &Conflict{it.Game, files[i].dest, info.Size(), f.Size}
		}
	}
	q.update(it.ID, func(x *Item) { x.Dir, x.Warning = dir, warning })

	if conflict != nil {
		decision := Skip
		if q.o.Decide != nil {
			decision = q.o.Decide(*conflict)
		}
		switch decision {
		case Skip:
			return Skipped, fmt.Errorf("already exists with another size: %s", conflict.Path)
		case Rename:
			q.update(it.ID, func(x *Item) { x.Renamed = true })
			if err := rename(files, dir); err != nil {
				return Failed, err
			}
		case Overwrite:
		}
	}

	var need int64
	missing := 0
	for _, f := range files {
		if f.have {
			j.done += f.remote.Size
			continue
		}
		missing++
		need += f.remote.Size
		if info, err := os.Stat(f.dest + ".part"); err == nil {
			need -= min(info.Size(), f.remote.Size)
		}
	}
	if missing == 0 {
		j.progress(true)
		return Skipped, nil
	}
	if q.o.Free != nil {
		if free, err := q.o.Free(existing(dir)); err == nil && free < uint64(need)+spare {
			return Failed, fmt.Errorf("not enough space: %d MB needed, %d MB free", (need+spare)>>20, free>>20)
		}
	}

	if ctx.Err() != nil {
		return Failed, ctx.Err()
	}
	for i := range files {
		_, err := os.Stat(files[i].dest)
		files[i].fresh = errors.Is(err, fs.ErrNotExist)
	}

	// The main file goes last: without it a half copied game does not show up
	// in the frontend.
	for i := len(files) - 1; i >= 0; i-- {
		if f := files[i]; !f.have {
			if err := j.fetch(ctx, f); err != nil {
				if context.Cause(ctx) == errCanceled {
					discard(files)
				}
				return Failed, fmt.Errorf("%s: %w", f.remote.Path, err)
			}
		}
	}
	return Done, nil
}

// discard removes what a cancelled download has put on the card.
func discard(files []file) {
	for _, f := range files {
		if f.have {
			continue
		}
		os.Remove(f.dest + ".part")
		os.Remove(f.dest + ".etag.part")
		if f.fresh {
			os.Remove(f.dest)
		}
	}
}

// rename moves the game out of the way of the existing one. The files of a
// multi file game keep their names, as disc sheets refer to them.
func rename(files []file, dir string) error {
	for n := 2; n < 100; n++ {
		var candidate []string
		if len(files) == 1 {
			ext := filepath.Ext(files[0].dest)
			candidate = []string{fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(files[0].dest, ext), n, ext)}
		} else {
			main := filepath.Base(files[0].dest)
			sub := filepath.Join(dir, fmt.Sprintf("%s (%d)", strings.TrimSuffix(main, filepath.Ext(main)), n))
			for _, f := range files {
				rel, err := filepath.Rel(filepath.Dir(files[0].dest), f.dest)
				if err != nil || !filepath.IsLocal(rel) {
					rel = filepath.Base(f.dest)
				}
				candidate = append(candidate, filepath.Join(sub, rel))
			}
		}
		free := true
		for _, c := range candidate {
			if _, err := os.Stat(c); !errors.Is(err, fs.ErrNotExist) {
				free = false
			}
		}
		if free {
			for i := range files {
				files[i].dest, files[i].have = candidate[i], false
			}
			return nil
		}
	}
	return errors.New("no free name to rename to")
}

func existing(dir string) string {
	for {
		if _, err := os.Stat(dir); err == nil || filepath.Dir(dir) == dir {
			return dir
		}
		dir = filepath.Dir(dir)
	}
}

func (j *job) fetch(ctx context.Context, f file) error {
	if err := os.MkdirAll(filepath.Dir(f.dest), 0o755); err != nil {
		return err
	}
	part, tag := f.dest+".part", f.dest+".etag.part"
	before := j.done
	failures := 0
	var best int64
	for {
		err := j.attempt(ctx, f, part, tag, before)
		if err == nil && j.q.o.Verify != nil && j.q.o.Verify() {
			err = j.verify(ctx, f, part)
		}
		if err == nil {
			break
		}
		var p permanent
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.As(err, &p) {
			return err
		}
		// Only attempts that get no further than the earlier ones count.
		if got := j.done - before; got > best {
			best, failures = got, 0
		}
		if failures >= len(j.q.o.Backoff) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(j.q.o.Backoff[failures]):
		}
		failures++
	}
	if err := os.Rename(part, f.dest); err != nil {
		return err
	}
	os.Remove(tag)
	return nil
}

func (j *job) get(ctx context.Context, endpoint string, f file, header http.Header) (*http.Response, error) {
	u := j.it.source.URL + endpoint + "?" + url.Values{"game": {j.it.Game.ID}, "file": {f.remote.Path}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, permanent{err}
	}
	req.Header = header
	if j.it.source.PIN != "" {
		req.Header.Set(server.PinHeader, j.it.source.PIN)
	}
	res, err := j.q.client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 400 {
		res.Body.Close()
		err := fmt.Errorf("the other device answered: %s", res.Status)
		if res.StatusCode < 500 {
			return nil, permanent{err}
		}
		return nil, err
	}
	return res, nil
}

// attempt brings part to its full size, resuming if the source is unchanged.
func (j *job) attempt(ctx context.Context, f file, part, tag string, before int64) error {
	var have int64
	etag, _ := os.ReadFile(tag)
	if info, err := os.Stat(part); err == nil && len(etag) > 0 && info.Size() <= f.remote.Size {
		have = info.Size()
	}
	j.done = before + have
	if have == f.remote.Size && have > 0 {
		return nil
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	idle := time.AfterFunc(j.q.o.Idle, cancel)
	defer idle.Stop()

	header := http.Header{}
	if have > 0 {
		header.Set("Range", "bytes="+strconv.FormatInt(have, 10)+"-")
		header.Set("If-Range", string(etag))
	}
	res, err := j.get(ctx, "/api/file", f, header)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	flags := os.O_WRONLY | os.O_CREATE | os.O_APPEND
	switch {
	case res.StatusCode == http.StatusOK:
		have, flags = 0, os.O_WRONLY|os.O_CREATE|os.O_TRUNC
		j.done = before
	case res.StatusCode != http.StatusPartialContent ||
		!strings.HasPrefix(res.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", have)):
		return fmt.Errorf("unexpected response: %s", res.Status)
	}
	out, err := os.OpenFile(part, flags, 0o644)
	if err != nil {
		return permanent{err}
	}
	defer out.Close()
	if err := os.WriteFile(tag, []byte(res.Header.Get("ETag")), 0o644); err != nil {
		return permanent{err}
	}

	buf := make([]byte, bufSize)
	for {
		n, readErr := res.Body.Read(buf)
		if n > 0 {
			idle.Reset(j.q.o.Idle)
			if have += int64(n); have > f.remote.Size {
				os.Remove(tag)
				return permanent{errors.New("the file is larger than listed – reload the list")}
			}
			if _, err := out.Write(buf[:n]); err != nil {
				return permanent{err}
			}
			j.done = before + have
			j.progress(false)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	if have != f.remote.Size {
		return fmt.Errorf("incomplete transfer: %d / %d bytes", have, f.remote.Size)
	}
	if err := out.Sync(); err != nil {
		return permanent{err}
	}
	j.progress(true)
	return out.Close()
}

func (j *job) verify(ctx context.Context, f file, part string) error {
	res, err := j.get(ctx, "/api/hash", f, http.Header{})
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var want struct{ SHA256 string }
	if err := json.NewDecoder(res.Body).Decode(&want); err != nil {
		return err
	}
	in, err := os.Open(part)
	if err != nil {
		return permanent{err}
	}
	defer in.Close()
	h := sha256.New()
	if _, err := io.Copy(h, in); err != nil {
		return permanent{err}
	}
	if hex.EncodeToString(h.Sum(nil)) != want.SHA256 {
		in.Close()
		os.Remove(part)
		j.done -= f.remote.Size
		return errors.New("checksum mismatch")
	}
	return nil
}

func (j *job) progress(force bool) {
	now := time.Now()
	if !force && now.Sub(j.last) < 200*time.Millisecond {
		return
	}
	j.last = now
	j.marks = append(j.marks, mark{now, j.done})
	for len(j.marks) > 2 && now.Sub(j.marks[1].at) >= window {
		j.marks = j.marks[1:]
	}
	var speed float64
	if d := now.Sub(j.marks[0].at).Seconds(); d > 0 {
		speed = max(0, float64(j.done-j.marks[0].bytes)/d)
	}
	j.q.update(j.it.ID, func(x *Item) {
		x.Done, x.Speed, x.ETA = j.done, speed, 0
		if speed > 0 {
			x.ETA = time.Duration(float64(x.Total-x.Done) / speed * float64(time.Second))
		}
	})
}

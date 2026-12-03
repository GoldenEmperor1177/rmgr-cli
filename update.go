package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const repo = "GoldenEmperor1177/rmgr-cli"

// cmdUpdate replaces this program with the latest release, after checking its SHA-256
// against the release's checksums file.
func cmdUpdate(ctx *context, args []string) error {
	if len(args) > 0 {
		return errors.New("usage: rmgr update")
	}
	if runtime.GOOS != "linux" || (runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64") {
		return fmt.Errorf("no release is built for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	name := fmt.Sprintf("rmgr-linux-%s", runtime.GOARCH)
	base := fmt.Sprintf("https://github.com/%s/releases/latest/download/", repo)
	client := &http.Client{Timeout: 2 * time.Minute}

	sums, err := fetch(client, base+"checksums.txt", 1<<16)
	if err != nil {
		return err
	}
	want, latest := "", ""
	scanner := bufio.NewScanner(strings.NewReader(string(sums)))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 2 && fields[1] == name {
			want = fields[0]
		}
		if len(fields) == 2 && fields[0] == "version" {
			latest = fields[1]
		}
	}
	if want == "" {
		return fmt.Errorf("the latest release has no %s", name)
	}
	if latest != "" && latest == version {
		fmt.Println("rmgr", version, "is the latest version.")
		return nil
	}
	binary, err := fetch(client, base+name, 64<<20)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(binary)
	if hex.EncodeToString(sum[:]) != want {
		return errors.New("the download does not match its checksum; nothing was changed")
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if self, err = filepath.EvalSymlinks(self); err != nil {
		return err
	}
	tmp := self + ".new"
	if err := os.WriteFile(tmp, binary, 0o755); err != nil {
		return fmt.Errorf("cannot write next to %s: %v", self, err)
	}
	if err := os.Rename(tmp, self); err != nil {
		os.Remove(tmp)
		return err
	}
	fmt.Printf("Updated rmgr %s to %s.\n", version, firstNonEmpty(latest, "the latest release"))
	return nil
}

func fetch(client *http.Client, url string, limit int64) ([]byte, error) {
	res, err := client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("cannot download %s: %v", url, err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("cannot download %s: %s", url, res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, limit))
}

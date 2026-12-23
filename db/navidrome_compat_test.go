//go:build compat

package db_test

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/apkatsikas/archiver/db"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gexec"

	_ "github.com/mattn/go-sqlite3"
)

const navidromeReleases = "https://github.com/navidrome/navidrome/releases"

// Runs the DB code against a DB populated by a real Navidrome, use make compat-check.
// Set NAVIDROME_VERSION to test a specific release instead of the latest.
var _ = Describe("Navidrome compatibility", Ordered, func() {
	const newFile = "tutti fruitti.mp3"
	const updatedFile = "hue lou.mp3"

	var sqliteHandler *db.SQLiteHandler
	var repository *db.MusicFoldersRepository
	var recently, future time.Time

	fileNames := func(mediaFiles []db.MediaFile) []string {
		var names []string
		for _, mediaFile := range mediaFiles {
			names = append(names, filepath.Base(mediaFile.Path))
		}
		return names
	}

	BeforeAll(func() {
		version := strings.TrimPrefix(os.Getenv("NAVIDROME_VERSION"), "v")
		if version == "" {
			version = latestNavidromeVersion()
		}
		By("Downloading Navidrome " + version)
		tempDir := GinkgoT().TempDir()
		navidrome := navidromeInstance{
			binary:   filepath.Join(tempDir, "navidrome"),
			dataDir:  filepath.Join(tempDir, "data"),
			musicDir: filepath.Join(tempDir, "music"),
		}
		downloadNavidrome(version, navidrome.binary)

		Expect(os.Mkdir(navidrome.dataDir, 0o755)).To(Succeed())
		for _, album := range []string{"huey lewis - sports", "mc5 - back in the usa"} {
			Expect(os.CopyFS(
				filepath.Join(navidrome.musicDir, album),
				os.DirFS(filepath.Join("..", "tests", "fixtures", album)))).To(Succeed())
		}

		By("Starting Navidrome to create the DB")
		navidrome.createDB()

		By("Scanning music")
		navidrome.scan()

		By("Modifying a file and scanning again")
		// Creation and update times are compared in whole seconds
		time.Sleep(2 * time.Second)
		now := time.Now()
		Expect(os.Chtimes(
			filepath.Join(navidrome.musicDir, "huey lewis - sports", updatedFile), now, now)).To(Succeed())
		navidrome.scan()

		sqliteHandler = &db.SQLiteHandler{}
		Expect(sqliteHandler.ConnectSQLite(filepath.Join(navidrome.dataDir, "navidrome.db"))).To(Succeed())
		DeferCleanup(func() { sqliteHandler.Db().Close() })
		repository = &db.MusicFoldersRepository{SqliteHandler: sqliteHandler}

		nowUTC := now.UTC()
		recently = nowUTC.Add(-10 * time.Minute)
		future = nowUTC.Add(10 * time.Minute)
	})

	It("finds new media files", func() {
		mediaFiles, err := repository.NewMediaFilesSinceDate(recently)
		Expect(err).NotTo(HaveOccurred())
		Expect(fileNames(mediaFiles)).To(ConsistOf(newFile, updatedFile))

		Expect(repository.NewMediaFilesSinceDate(future)).To(BeEmpty())
	})

	It("finds updated media files", func() {
		mediaFiles, err := repository.UpdatedMediaFilesSinceDate(recently)
		Expect(err).NotTo(HaveOccurred())
		Expect(fileNames(mediaFiles)).To(ContainElement(updatedFile))

		Expect(repository.UpdatedMediaFilesSinceDate(future)).To(BeEmpty())
	})

	It("reads all media files and their library", func() {
		mediaFiles, err := repository.AllMediaFiles()
		Expect(err).NotTo(HaveOccurred())
		Expect(fileNames(mediaFiles)).To(ConsistOf(newFile, updatedFile))

		libraryRepository := &db.LibraryRepository{SqliteHandler: sqliteHandler}
		for _, mediaFile := range mediaFiles {
			Expect(mediaFile.CreatedAt).To(BeTemporally("~", time.Now(), 10*time.Minute))
			Expect(mediaFile.UpdatedAt).To(BeTemporally("~", time.Now(), 10*time.Minute))

			library, err := libraryRepository.LibraryById(mediaFile.LibraryId)
			Expect(err).NotTo(HaveOccurred())
			Expect(filepath.Join(library.Path, mediaFile.Path)).To(BeAnExistingFile())
		}
	})

	It("creates a backup", func() {
		backup := filepath.Join(GinkgoT().TempDir(), "backup.sqlite")
		adminRepository := &db.AdminRepository{SqliteHandler: sqliteHandler}
		Expect(adminRepository.CreateBackup(backup)).To(Succeed())
		Expect(backup).To(BeAnExistingFile())
	})
})

type navidromeInstance struct {
	binary   string
	dataDir  string
	musicDir string
}

func (n navidromeInstance) start(args ...string) *gexec.Session {
	command := exec.Command(n.binary, append(args, "--datafolder", n.dataDir, "--musicfolder", n.musicDir)...)
	// A non-UTC zone catches timestamps that lose their offset
	command.Env = append(os.Environ(), "TZ=America/New_York")
	session, err := gexec.Start(command, GinkgoWriter, GinkgoWriter)
	Expect(err).NotTo(HaveOccurred())
	DeferCleanup(func() { session.Kill().Wait(10 * time.Second) })
	return session
}

// createDB runs the server until it is ready, as the scan command does not create the DB schema
func (n navidromeInstance) createDB() {
	port := freePort()
	server := n.start("--address", "127.0.0.1", "--port", port)
	Eventually(func() error {
		if server.ExitCode() != -1 {
			return StopTrying("Navidrome exited before it was ready")
		}
		response, err := http.Get("http://127.0.0.1:" + port + "/ping")
		if err != nil {
			return err
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return fmt.Errorf("ping returned %v", response.Status)
		}
		return nil
	}, time.Minute, 250*time.Millisecond).Should(Succeed())
	// Navidrome's exit code depends on what it was doing when stopped
	Eventually(server.Terminate(), 30*time.Second).Should(gexec.Exit())
}

func (n navidromeInstance) scan() {
	Eventually(n.start("scan", "--full", "--nobanner"), time.Minute).Should(gexec.Exit(0))
}

func freePort() string {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	Expect(err).NotTo(HaveOccurred())
	defer listener.Close()
	_, port, err := net.SplitHostPort(listener.Addr().String())
	Expect(err).NotTo(HaveOccurred())
	return port
}

// latestNavidromeVersion follows the redirect from releases/latest to releases/tag/v<version>
func latestNavidromeVersion() string {
	response, err := http.Head(navidromeReleases + "/latest")
	Expect(err).NotTo(HaveOccurred())
	defer response.Body.Close()
	Expect(response).To(HaveHTTPStatus(http.StatusOK))
	tag := path.Base(response.Request.URL.Path)
	Expect(tag).To(HavePrefix("v"))
	return strings.TrimPrefix(tag, "v")
}

func downloadNavidrome(version string, destination string) {
	response, err := http.Get(fmt.Sprintf("%[1]v/download/v%[2]v/navidrome_%[2]v_%[3]v_%[4]v.tar.gz",
		navidromeReleases, version, runtime.GOOS, runtime.GOARCH))
	Expect(err).NotTo(HaveOccurred())
	defer response.Body.Close()
	Expect(response).To(HaveHTTPStatus(http.StatusOK))

	uncompressed, err := gzip.NewReader(response.Body)
	Expect(err).NotTo(HaveOccurred())
	archive := tar.NewReader(uncompressed)
	for {
		header, err := archive.Next()
		Expect(err).NotTo(HaveOccurred(), "navidrome binary not found in the release archive")
		if path.Base(header.Name) == "navidrome" && header.Typeflag == tar.TypeReg {
			break
		}
	}

	binary, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY, 0o755)
	Expect(err).NotTo(HaveOccurred())
	_, err = io.Copy(binary, archive)
	Expect(err).NotTo(HaveOccurred())
	Expect(binary.Close()).To(Succeed())
}

package db_test

import (
	"os"
	"path/filepath"
	"time"

	"github.com/apkatsikas/archiver/db"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	_ "github.com/mattn/go-sqlite3"
)

// Runs against a DB populated by a real Navidrome, see scripts/compat-check.sh.
// The script scans two files, then modifies one of them and scans again.
var _ = Describe("Navidrome compatibility", func() {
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

	BeforeEach(func() {
		dbPath := os.Getenv("NAVIDROME_COMPAT_DB")
		if dbPath == "" {
			Skip("NAVIDROME_COMPAT_DB is not set, use make compat-check")
		}
		Expect(dbPath).To(BeAnExistingFile())

		sqliteHandler = &db.SQLiteHandler{}
		Expect(sqliteHandler.ConnectSQLite(dbPath)).To(Succeed())
		DeferCleanup(func() { sqliteHandler.Db().Close() })
		repository = &db.MusicFoldersRepository{SqliteHandler: sqliteHandler}

		nowUTC := time.Now().UTC()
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

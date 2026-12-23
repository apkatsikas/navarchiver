package db_test

import (
	"time"

	"github.com/apkatsikas/archiver/db"
	testutils "github.com/apkatsikas/archiver/tests/test-utils"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	_ "github.com/mattn/go-sqlite3"
)

var _ = Describe("Integer millisecond timestamps (Navidrome v0.66.0 and later)", func() {
	const mediaFilesPerFolder = 3

	var testDbFullPath string
	var repository *db.MusicFoldersRepository

	setup := func(crazyCreated, crazyUpdated, guyCreated, guyUpdated int) {
		Expect(testutils.UpdateMediaFileRecordCreatedAndUpdatedAt(
			testDbFullPath, crazyCreated, crazyUpdated, crazyRhythms, lastQueryEnded)).To(Succeed())
		Expect(testutils.UpdateMediaFileRecordCreatedAndUpdatedAt(
			testDbFullPath, guyCreated, guyUpdated, guyIncognito, lastQueryEnded)).To(Succeed())
		Expect(testutils.ConvertMediaFileTimestampsToMillis(testDbFullPath)).To(Succeed())
	}

	BeforeEach(func() {
		var err error
		testDbFullPath, err = testutils.SetupTestDb("fakenavidrome")
		Expect(err).NotTo(HaveOccurred())
		sqliteHandler := &db.SQLiteHandler{}
		Expect(sqliteHandler.ConnectSQLite(testDbFullPath)).To(Succeed())
		DeferCleanup(func() { sqliteHandler.Db().Close() })
		repository = &db.MusicFoldersRepository{SqliteHandler: sqliteHandler}
	})

	It("finds only media files created after the cutoff", func() {
		setup(-10, -10, 5, 5)

		mediaFiles, err := repository.NewMediaFilesSinceDate(lastQueryEnded)

		Expect(err).NotTo(HaveOccurred())
		Expect(mediaFiles).To(HaveLen(mediaFilesPerFolder))
		for _, mediaFile := range mediaFiles {
			Expect(mediaFile.Path).To(HavePrefix(guyIncognito))
			Expect(mediaFile.CreatedAt).To(Equal(lastQueryEnded.Add(5 * time.Minute)))
		}
	})

	It("finds only media files updated after both the cutoff and their creation", func() {
		setup(-10, 10, 5, 5)

		mediaFiles, err := repository.UpdatedMediaFilesSinceDate(lastQueryEnded)

		Expect(err).NotTo(HaveOccurred())
		Expect(mediaFiles).To(HaveLen(mediaFilesPerFolder))
		for _, mediaFile := range mediaFiles {
			Expect(mediaFile.Path).To(HavePrefix(crazyRhythms))
			Expect(mediaFile.CreatedAt).To(Equal(lastQueryEnded.Add(-10 * time.Minute)))
			Expect(mediaFile.UpdatedAt).To(Equal(lastQueryEnded.Add(10 * time.Minute)))
		}
	})

	It("reads all media files, with NULL timestamps as the zero time", func() {
		setup(-10, 10, 5, 5)
		Expect(testutils.ClearMediaFileTimestamps(testDbFullPath, guyIncognito)).To(Succeed())

		mediaFiles, err := repository.AllMediaFiles()

		Expect(err).NotTo(HaveOccurred())
		Expect(mediaFiles).To(HaveLen(2 * mediaFilesPerFolder))
		Expect(mediaFiles).To(ContainElement(HaveField("CreatedAt", time.Time{})))
		Expect(mediaFiles).To(ContainElement(HaveField("CreatedAt", lastQueryEnded.Add(-10*time.Minute))))
	})
})

package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/apkatsikas/archiver/db"
	"github.com/apkatsikas/archiver/fileutil"
	"github.com/apkatsikas/archiver/filter"
	"github.com/apkatsikas/archiver/runner"
	storageclient "github.com/apkatsikas/archiver/storage-client"
	flagutil "github.com/apkatsikas/archiver/util/flag"
	"github.com/apkatsikas/archiver/zipper"

	_ "github.com/mattn/go-sqlite3"
)

func main() {
	fu := flagutil.Get()
	fu.Setup()

	var err error
	switch fu.RunMode {
	case flagutil.RunModeLedger:
		err = runLedger()
	case flagutil.RunModeBatch:
		err = runBatch(fu)
	default:
		err = performScheduledArchive(fu)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "ARCHIVER: %v\n", err)
		os.Exit(1)
	}
}

func runLedger() error {
	arguments := flag.Args()

	if len(arguments) < 2 {
		return fmt.Errorf("ledger mode requires arguments for sqlite DB file and output file")
	}

	sqliteDbFile := arguments[0]
	ledgerOutputFile := arguments[1]

	sqliteHandler := &db.SQLiteHandler{}
	sqliteHandler.ConnectSQLite(sqliteDbFile)
	mfr := &db.MusicFoldersRepository{SqliteHandler: sqliteHandler}
	libraryRepository := &db.LibraryRepository{SqliteHandler: sqliteHandler}
	runn := &runner.Runner{MusicFoldersRepository: mfr,
		LibraryRepository: libraryRepository, FileSystemOperator: &fileutil.FileSystemOperator{}}

	if err := runn.BuildLedger(ledgerOutputFile); err != nil {
		return err
	}
	return nil
}

func runBatch(flagUtil *flagutil.FlagUtil) error {
	arguments := flag.Args()

	if len(arguments) < 1 {
		return fmt.Errorf("batch mode requires arguments for ledger file")
	}

	ledgerFile := arguments[0]

	fso := &fileutil.FileSystemOperator{}

	zipper := &zipper.Zipper{
		FileSystemOperator: fso,
	}
	zipper.SetFileLimits(uint(flagUtil.FileSizeLimit), uint(flagUtil.FileCountLimit))

	runn := &runner.Runner{
		FileSystemOperator: fso,
		Zipper:             zipper,
		StorageClient:      storageclient.New(),
	}

	if err := runn.RunBatch(ledgerFile); err != nil {
		return err
	}
	return nil
}

func performScheduledArchive(flagUtil *flagutil.FlagUtil) error {
	arguments := flag.Args()

	if len(arguments) < 2 {
		return fmt.Errorf("scheduled mode requires arguments for navidrome DB path and archive DB path")
	}

	navidromeDbPath := arguments[0]
	archiveDbPath := arguments[1]

	sqliteHandlerArchiveRun := &db.SQLiteHandler{}
	if err := sqliteHandlerArchiveRun.ConnectSQLite(archiveDbPath); err != nil {
		return err
	}

	sqliteNavidrome := &db.SQLiteHandler{}
	if err := sqliteNavidrome.ConnectSQLite(navidromeDbPath); err != nil {
		return err
	}

	fso := &fileutil.FileSystemOperator{}
	zipper := &zipper.Zipper{
		FileSystemOperator: fso,
	}
	zipper.SetFileLimits(uint(flagUtil.FileSizeLimit), uint(flagUtil.FileCountLimit))

	runn := &runner.Runner{
		FilterService:          &filter.FilterService{},
		StorageClient:          storageclient.New(),
		MusicFoldersRepository: &db.MusicFoldersRepository{SqliteHandler: sqliteNavidrome},
		ArchiveRunRepository:   &db.ArchiveRunRepository{SqliteHandler: sqliteHandlerArchiveRun},
		AdminRepository:        &db.AdminRepository{SqliteHandler: sqliteNavidrome},
		LibraryRepository:      &db.LibraryRepository{SqliteHandler: sqliteNavidrome},
		Zipper:                 zipper,
		FileSystemOperator:     fso,
	}

	if err := runn.RunScheduled(); err != nil {
		return err
	}
	return nil
}

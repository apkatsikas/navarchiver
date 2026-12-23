package db

import (
	"database/sql"
	"time"
)

type MediaFile struct {
	Id        string
	Path      string
	CreatedAt time.Time
	UpdatedAt time.Time
	LibraryId int
}

type MusicFoldersRepository struct {
	SqliteHandler *SQLiteHandler
}

func (pr *MusicFoldersRepository) NewMediaFilesSinceDate(cutoffTime time.Time) ([]MediaFile, error) {
	statement, err := pr.SqliteHandler.Db().Prepare(
		"SELECT id, path, created_at, library_id FROM media_file WHERE created_at > ?")
	if err != nil {
		return nil, err
	}
	defer statement.Close()

	rows, err := statement.Query(cutoffTime.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var all []MediaFile
	for rows.Next() {
		var mediaFile MediaFile
		var createdAt int64
		if err := rows.Scan(
			&mediaFile.Id, &mediaFile.Path, &createdAt, &mediaFile.LibraryId); err != nil {
			return nil, err
		}
		mediaFile.CreatedAt = time.UnixMilli(createdAt).UTC()
		all = append(all, mediaFile)
	}
	return all, nil
}

func (mfr *MusicFoldersRepository) UpdatedMediaFilesSinceDate(cutoffTime time.Time) ([]MediaFile, error) {
	statement, err := mfr.SqliteHandler.Db().Prepare(
		"SELECT id, path, created_at, updated_at, library_id " +
			"FROM media_file WHERE updated_at / 1000 > created_at / 1000 " +
			"AND updated_at > ?")
	if err != nil {
		return nil, err
	}
	defer statement.Close()

	rows, err := statement.Query(cutoffTime.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	all, err := mfr.mediaFilesFromRows(rows)
	if err != nil {
		return nil, err
	}
	return all, nil
}

func (mfr *MusicFoldersRepository) AllMediaFiles() ([]MediaFile, error) {
	rows, err := mfr.SqliteHandler.Db().Query(
		"SELECT id, path, COALESCE(created_at, 0), COALESCE(updated_at, 0), library_id FROM media_file")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	all, err := mfr.mediaFilesFromRows(rows)
	if err != nil {
		return nil, err
	}
	return all, nil
}

func (mfr *MusicFoldersRepository) mediaFilesFromRows(rows *sql.Rows) ([]MediaFile, error) {
	var all []MediaFile
	for rows.Next() {
		var mediaFile MediaFile
		var createdAt, updatedAt int64
		if err := rows.Scan(
			&mediaFile.Id, &mediaFile.Path, &createdAt,
			&updatedAt, &mediaFile.LibraryId); err != nil {
			return nil, err
		}
		mediaFile.CreatedAt = time.UnixMilli(createdAt).UTC()
		mediaFile.UpdatedAt = time.UnixMilli(updatedAt).UTC()
		all = append(all, mediaFile)
	}
	return all, nil
}

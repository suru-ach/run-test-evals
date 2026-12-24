package filereader

import (
	"log"
	"os"
)

type File struct {
	Filename		string
	Processed		bool
}

const (
	defaultDatasetDir = "datasets"
	defaultContextFile = "processed_files.txt"
)

type FileReader struct {}

func NewFileReader() *FileReader {
	return &FileReader{}
}

func (fr* FileReader)ListFiles() ([]File, error) {
	entries, err := os.ReadDir(defaultDatasetDir)
	if err != nil {
		return nil, err
	}

	var files []File
	for _, entry := range entries {
		file_entry := File{
			Filename: entry.Name(),
			Processed: false,
		}
		files = append(files, file_entry)
	}

	return files, nil
}

func (fr* FileReader)Run() {
	files, err := fr.ListFiles()
	if err != nil {
		log.Fatalf("FileReader: error listing files: %v", err)
	}

	for _, file := range files {
		println(file.Filename)
	}
}

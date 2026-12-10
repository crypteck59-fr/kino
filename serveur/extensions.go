package main

import (
	"path"
	"strings"
)

// Extensions des fichiers vidéo reconnus (les ISO Blu-ray compris).
var extensionsVideo = map[string]bool{
	".mkv": true, ".mp4": true, ".m4v": true, ".avi": true, ".mov": true, ".ts": true,
	".m2ts": true, ".mts": true, ".webm": true, ".wmv": true, ".mpg": true, ".mpeg": true, ".iso": true,
}

func extVideo(nom string) bool {
	return extensionsVideo[strings.ToLower(path.Ext(nom))]
}

func estISO(nom string) bool {
	return strings.EqualFold(path.Ext(nom), ".iso")
}

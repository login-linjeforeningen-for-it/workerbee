package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
	"workerbee/internal"
	"workerbee/repositories"

	"github.com/chai2010/webp"
	"github.com/disintegration/imaging"
)

type CompressorService struct {
	isRunning  atomic.Bool
	imageRepo  repositories.ImageRepository
	albumsRepo repositories.AlbumsRepository
}

func initCompressor(cmpr *CompressorService) {
	ctx := context.Background()
	go func() {
		ticker := time.NewTicker(1 * time.Hour)

		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				log.Println("Compressing albums...")
				err := cmpr.CompressAllAlbums(ctx)
				if err != nil {
					log.Printf("Error compressing albums: %v\n", err)
				} else {
					log.Println("Successfully compressed album images")
				}
			case <-ctx.Done():
				return
			}
		}
	}()
}

func NewCompressorService(imageRepo repositories.ImageRepository, albumsRepo repositories.AlbumsRepository) *CompressorService {
	compressor := &CompressorService{
		imageRepo:  imageRepo,
		albumsRepo: albumsRepo,
	}

	initCompressor(compressor)

	return compressor
}

func isRawKey(filename string) bool {
	split := strings.Split(filename, "_")
	if len(split) < 3 {
		return false
	}
	return split[2] == "raw"
}

func compressedKeyFromRaw(rawKey string) string {
	newKey := strings.Replace(rawKey, "_raw_", "_", 1)

	ext := filepath.Ext(newKey)
	if ext != "" {
		newKey = strings.TrimSuffix(newKey, ext) + ".webp"
	} else if !strings.HasSuffix(newKey, ".webp") {
		newKey += ".webp"
	}

	if !strings.HasPrefix(newKey, internal.ALBUM_PATH) {
		newKey = internal.ALBUM_PATH + newKey
	}

	return newKey
}

func (cs *CompressorService) CompressAllAlbums(ctx context.Context) error {
	if !cs.isRunning.CompareAndSwap(false, true) {
		return nil
	}

	defer cs.isRunning.Store(false)

	images, err := cs.imageRepo.GetImagesInPath(ctx, internal.ALBUM_PATH)
	if err != nil {
		return err
	}

	rawImages := []string{}
	for _, img := range images {
		if isRawKey(img) {
			rawImages = append(rawImages, img)
		}
	}

	var failed error
	for _, rel := range rawImages {
		if err := cs.compressAlbumImage(ctx, rel); err != nil {
			failed = errors.Join(failed, fmt.Errorf("%s: %w", rel, err))
		}
	}
	return failed
}

func (cs *CompressorService) compressAlbumImage(ctx context.Context, rel string) error {
	albumID, _, found := strings.Cut(rel, "/")
	if !found {
		return nil
	}
	rawKey := internal.ALBUM_PATH + rel

	rc, _, err := cs.imageRepo.GetObject(ctx, rawKey)
	if err != nil {
		return err
	}
	defer rc.Close()

	buf, err := cs.compressImageStream(rc)
	if err != nil {
		return err
	}

	if err := cs.imageRepo.UploadImage(ctx, compressedKeyFromRaw(rel), "image/webp", buf); err != nil {
		return err
	}

	return cs.albumsRepo.DeleteAlbumImage(ctx, rawKey, albumID)
}

func (cs *CompressorService) compressImageStream(src io.Reader) (*bytes.Buffer, error) {
	limited, err := internal.LimitImagePixels(src)
	if err != nil {
		return nil, err
	}

	img, err := imaging.Decode(limited, imaging.AutoOrientation(true))
	if err != nil {
		return nil, err
	}

	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	newW, newH := internal.DownscaleImage(w, h)
	if newW != w || newH != h {
		img = imaging.Resize(img, newW, newH, imaging.Lanczos)
	}

	buf := new(bytes.Buffer)
	if err := webp.Encode(buf, img, &webp.Options{Lossless: false, Quality: 80}); err != nil {
		return nil, err
	}

	return buf, nil
}

package main

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"mime/multipart"
)

// The emulated AP can drop the connection while receiving large JPEGs.
// Keep the original for the WLAN fallback frame, and send a smaller JPEG to the AP.
func compactJPEGUpload(fields map[string][]string, filename string, data []byte, limit int) ([]byte, string, error) {
	compressed, err := jpegBelowLimit(data, limit)
	if err != nil {
		return nil, "", err
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for name, values := range fields {
		for _, value := range values {
			if err := writer.WriteField(name, value); err != nil {
				return nil, "", err
			}
		}
	}
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return nil, "", err
	}
	if _, err := part.Write(compressed); err != nil {
		return nil, "", err
	}
	if err := writer.Close(); err != nil {
		return nil, "", err
	}
	return body.Bytes(), writer.FormDataContentType(), nil
}

func jpegBelowLimit(data []byte, limit int) ([]byte, error) {
	picture, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	bounds := picture.Bounds()
	scale := min(1, float64(panelWidth)/float64(bounds.Dx()), float64(panelHeight)/float64(bounds.Dy()))
	if scale < 1 {
		picture = resizeJPEG(picture, max(1, int(float64(bounds.Dx())*scale)), max(1, int(float64(bounds.Dy())*scale)))
	}
	var compressed bytes.Buffer
	for {
		for _, quality := range []int{85, 72, 60, 45, 30, 15} {
			compressed.Reset()
			if err := jpeg.Encode(&compressed, picture, &jpeg.Options{Quality: quality}); err != nil {
				return nil, err
			}
			if compressed.Len() <= limit {
				return compressed.Bytes(), nil
			}
		}
		bounds = picture.Bounds()
		if bounds.Dx() == 1 && bounds.Dy() == 1 {
			return nil, fmt.Errorf("JPEG exceeds %d bytes even at minimum size", limit)
		}
		picture = resizeJPEG(picture, max(1, bounds.Dx()/2), max(1, bounds.Dy()/2))
	}
}

func resizeJPEG(source image.Image, width, height int) image.Image {
	bounds := source.Bounds()
	result := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			result.Set(x, y, source.At(bounds.Min.X+x*bounds.Dx()/width, bounds.Min.Y+y*bounds.Dy()/height))
		}
	}
	return result
}

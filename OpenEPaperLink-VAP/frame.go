package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
)

const (
	panelWidth  = 960
	panelHeight = 672
	rowBytes    = panelWidth / 2 / 8
	planeBytes  = rowBytes * panelHeight
)

func decodeBitmap(data []byte) (image.Image, error) {
	invalid := errors.New("expected an uncompressed 24-bit or 32-bit BMP")
	if len(data) < 54 || binary.LittleEndian.Uint32(data[14:]) < 40 ||
		binary.LittleEndian.Uint16(data[26:]) != 1 || binary.LittleEndian.Uint32(data[30:]) != 0 {
		return nil, invalid
	}
	offset := int(binary.LittleEndian.Uint32(data[10:]))
	width := int(int32(binary.LittleEndian.Uint32(data[18:])))
	height := int(int32(binary.LittleEndian.Uint32(data[22:])))
	depth := int(binary.LittleEndian.Uint16(data[28:]))
	topDown := height < 0
	if topDown {
		height = -height
	}
	if width < 1 || width > 4096 || height < 1 || height > 4096 ||
		offset < 54 || offset > len(data) || (depth != 24 && depth != 32) {
		return nil, invalid
	}
	stride := (width*(depth/8) + 3) &^ 3
	if height > (len(data)-offset)/stride {
		return nil, invalid
	}
	result := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		source := y
		if !topDown {
			source = height - y - 1
		}
		line := data[offset+source*stride:]
		for x := 0; x < width; x++ {
			at := x * (depth / 8)
			i := result.PixOffset(x, y)
			copy(result.Pix[i:i+4], []byte{line[at+2], line[at+1], line[at], 255})
		}
	}
	return result, nil
}

func makeFrame(data []byte, mime string) ([]byte, error) {
	var picture image.Image
	var err error
	if mime == "image/bmp" {
		picture, err = decodeBitmap(data)
	} else {
		config, _, configErr := image.DecodeConfig(bytes.NewReader(data))
		if configErr != nil || config.Width < 1 || config.Height < 1 || config.Width > 4096 || config.Height > 4096 {
			return nil, errors.New("invalid image dimensions")
		}
		picture, _, err = image.Decode(bytes.NewReader(data))
	}
	if err != nil {
		return nil, err
	}

	bounds := picture.Bounds()
	scale := math.Min(float64(panelWidth)/float64(bounds.Dx()), float64(panelHeight)/float64(bounds.Dy()))
	width := max(1, int(float64(bounds.Dx())*scale))
	height := max(1, int(float64(bounds.Dy())*scale))
	left, top := (panelWidth-width)/2, (panelHeight-height)/2
	frame := make([]byte, 4*planeBytes)
	current := make([][2]float64, width+2)
	next := make([][2]float64, width+2)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			r16, g16, b16, alpha := picture.At(bounds.Min.X+x*bounds.Dx()/width, bounds.Min.Y+y*bounds.Dy()/height).RGBA()
			r := float64((r16 + 65535 - alpha) >> 8)
			g := float64((g16 + 65535 - alpha) >> 8)
			b := float64((b16 + 65535 - alpha) >> 8)
			brightness := min(1.0, max(0.0, (0.2126*r+0.7152*g+0.0722*b-18)/222))
			red := min(0.96, max(0.0, r-max(g, b)-19)/105, brightness/0.22, (1-brightness)/0.78)
			white := brightness - 0.22*red + current[x+1][0]
			red += current[x+1][1]
			black := 1 - white - red
			panelX := x + left
			offset := (panelX/(panelWidth/2))*2*planeBytes + (y+top)*rowBytes + (panelX%(panelWidth/2))/8
			bit := byte(0x80 >> (panelX % 8))
			if red > max(black, white) {
				frame[offset+planeBytes] |= bit
				red--
			} else if white >= black {
				white--
			} else {
				frame[offset] |= bit
			}
			for channel, residual := range [2]float64{white, red} {
				current[x+2][channel] += residual * 7 / 16
				next[x][channel] += residual * 3 / 16
				next[x+1][channel] += residual * 5 / 16
				next[x+2][channel] += residual / 16
			}
		}
		current, next = next, current
		clear(next)
	}
	return frame, nil
}

// Package captchasvc 提供零外部依赖的纯 Go 图形算术验证码生成与 Redis 一次性原子核销服务。
//
// 安全要点：
//   - 使用 crypto/rand 生成随机算术题（如 "14 - 6 = ?" / "8 + 7 = ?"）与 128-bit 不可预测 captcha_id；
//   - 输出真实光栅 PNG（data:image/png;base64,...），带字符随机旋转/抖动、干扰波浪线与噪点；
//   - 核销使用 Redis Lua 原子「GET + DEL」一次性消费：无论答对还是答错立即作废，杜绝同一验证码被并发重放或穷举。
package captchasvc

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"math/big"
	randv2 "math/rand/v2"
	"strconv"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"

	"novelagent/common/errx"
	"novelagent/common/redisx"
)

const (
	// CaptchaTTLSec 图形验证码在 Redis 中的有效期（3 分钟）。
	CaptchaTTLSec = 180
	// MaxGeneratePerIPMinute 单 IP 每分钟最多领取 30 张验证码，防止恶意刷生图消耗 CPU。
	MaxGeneratePerIPMinute = 30
	generateWindowSec      = 60

	imgWidth  = 144
	imgHeight = 46
)

// luaVerifyAndConsumeCaptcha 原子读取并立即删除验证码答案，确保每个 captcha_id 严格一次性使用：
// 返回值：1=验证通过，0=不存在或已过期，-1=答案错误（同样已销毁）。
const luaVerifyAndConsumeCaptcha = `
local ans = redis.call('GET', KEYS[1])
if not ans then
	return 0
end
redis.call('DEL', KEYS[1])
if ans == ARGV[1] then
	return 1
end
return -1
`

// Challenge 表示生成好的图形验证码对外载荷（不含明文答案）。
type Challenge struct {
	ID          string
	ImageBase64 string
	ExpiresIn   int64
}

// Service 封装图形算术验证码的生成、限流与 Redis 核销。
type Service struct {
	Redis *redis.Redis
}

// Generate 为指定客户端 IP 生成一张新的图形算术验证码并写入 Redis（3 分钟有效）。
func (s *Service) Generate(ctx context.Context, clientIP string) (*Challenge, error) {
	rateKey := redisx.KeyAuthCaptchaIP.Key(redisx.HashIP(clientIP))
	allowed, err := redisx.AcquireFixedWindow(ctx, s.Redis, rateKey, MaxGeneratePerIPMinute, generateWindowSec)
	if err != nil {
		logx.WithContext(ctx).Errorf("验证码领图限流 Redis 异常（直接拦截）: %v", err)
		return nil, errx.ErrUnavailable
	}
	if !allowed {
		return nil, errx.ErrLoginRateLimited
	}

	expr, answer, err := generateArithmetic()
	if err != nil {
		return nil, err
	}
	imgDataURI, err := renderArithmeticPNG(expr)
	if err != nil {
		return nil, err
	}

	id, err := newCaptchaID()
	if err != nil {
		return nil, err
	}
	storeKey := redisx.KeyAuthCaptcha.Key(id)
	if err := s.Redis.SetexCtx(ctx, storeKey, answer, CaptchaTTLSec); err != nil {
		logx.WithContext(ctx).Errorf("写入图形验证码 Redis 异常: %v", err)
		return nil, errx.ErrUnavailable
	}

	return &Challenge{
		ID:          id,
		ImageBase64: imgDataURI,
		ExpiresIn:   CaptchaTTLSec,
	}, nil
}

// Verify 一次性原子核销验证码（答对或答错均立刻销毁）；Redis 故障直接 Fail-Closed 返回 ErrUnavailable。
func (s *Service) Verify(ctx context.Context, captchaID, code string) error {
	id := strings.TrimSpace(captchaID)
	ans := strings.TrimSpace(code)
	if !isValidCaptchaID(id) || ans == "" || len(ans) > 8 {
		return errx.ErrCaptchaInvalid
	}

	storeKey := redisx.KeyAuthCaptcha.Key(id)
	res, err := s.Redis.EvalCtx(ctx, luaVerifyAndConsumeCaptcha, []string{storeKey}, ans)
	if err != nil {
		logx.WithContext(ctx).Errorf("核销图形验证码 Redis 异常（直接拦截）: %v", err)
		return errx.ErrUnavailable
	}
	if redisx.ParseInt64(res) != 1 {
		return errx.ErrCaptchaInvalid
	}
	return nil
}

func newCaptchaID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "cap_" + hex.EncodeToString(b), nil
}

func isValidCaptchaID(id string) bool {
	if len(id) != 36 || !strings.HasPrefix(id, "cap_") {
		return false
	}
	for i := 4; i < len(id); i++ {
		c := id[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func randInt(minVal, maxVal int) (int, error) {
	span := int64(maxVal - minVal + 1)
	n, err := rand.Int(rand.Reader, big.NewInt(span))
	if err != nil {
		return 0, err
	}
	return minVal + int(n.Int64()), nil
}

// generateArithmetic 生成人类一眼可读、结果恒为正整数的加/减/乘算术题，
// 将答案均匀覆盖至 1~178 宽区间，把零 OCR 盲猜单值命中率压低至 ~1%。
func generateArithmetic() (expr string, answer string, err error) {
	op, err := randInt(0, 2)
	if err != nil {
		return "", "", err
	}
	switch op {
	case 0: // 两位数加法（答案 22~178）
		a, err := randInt(11, 89)
		if err != nil {
			return "", "", err
		}
		b, err := randInt(11, 89)
		if err != nil {
			return "", "", err
		}
		return fmt.Sprintf("%d+%d=?", a, b), strconv.Itoa(a + b), nil
	case 1: // 两位数减法（答案 1~88，恒为正整数）
		a, err := randInt(40, 99)
		if err != nil {
			return "", "", err
		}
		b, err := randInt(11, 39)
		if err != nil {
			return "", "", err
		}
		return fmt.Sprintf("%d-%d=?", a, b), strconv.Itoa(a - b), nil
	default: // 简单乘法（答案 9~144，心算直观）
		a, err := randInt(3, 12)
		if err != nil {
			return "", "", err
		}
		b, err := randInt(3, 12)
		if err != nil {
			return "", "", err
		}
		return fmt.Sprintf("%dx%d=?", a, b), strconv.Itoa(a * b), nil
	}
}

// 5x7 像素点阵字模，仅包含算术验证码所需字符，保证清晰可读且零字体文件依赖。
var glyph5x7 = map[rune][7]string{
	'0': {".111.", "1...1", "1..11", "1.1.1", "11..1", "1...1", ".111."},
	'1': {"..1..", ".11..", "..1..", "..1..", "..1..", "..1..", ".111."},
	'2': {".111.", "1...1", "....1", "..11.", ".1...", "1....", "11111"},
	'3': {"1111.", "....1", "....1", ".111.", "....1", "....1", "1111."},
	'4': {"...1.", "..11.", ".1.1.", "1..1.", "11111", "...1.", "...1."},
	'5': {"11111", "1....", "1111.", "....1", "....1", "1...1", ".111."},
	'6': {".111.", "1....", "1111.", "1...1", "1...1", "1...1", ".111."},
	'7': {"11111", "....1", "...1.", "..1..", ".1...", ".1...", ".1..."},
	'8': {".111.", "1...1", "1...1", ".111.", "1...1", "1...1", ".111."},
	'9': {".111.", "1...1", "1...1", ".1111", "....1", "...1.", ".11.."},
	'+': {".....", "..1..", "..1..", "11111", "..1..", "..1..", "....."},
	'-': {".....", ".....", ".....", "11111", ".....", ".....", "....."},
	'x': {".....", "1...1", ".1.1.", "..1..", ".1.1.", "1...1", "....."},
	'=': {".....", ".....", "11111", ".....", "11111", ".....", "....."},
	'?': {".111.", "1...1", "....1", "..11.", "..1..", ".....", "..1.."},
}

var darkPalette = []color.RGBA{
	{R: 30, G: 58, B: 138, A: 255}, // 深靛蓝
	{R: 127, G: 29, B: 29, A: 255}, // 深绯红
	{R: 20, G: 83, B: 45, A: 255},  // 深松绿
	{R: 88, G: 28, B: 135, A: 255}, // 深紫罗兰
	{R: 124, G: 45, B: 18, A: 255}, // 深赭石
}

// visualRandInt 仅供纯视觉干扰渲染使用（math/rand/v2 零堆分配、无系统调用，避免每张图数百次 crypto/rand）。
func visualRandInt(minVal, maxVal int) int {
	return minVal + randv2.IntN(maxVal-minVal+1)
}

// renderArithmeticPNG 将算术表达式绘制为带浅色渐变背景、字符微旋/抖动、波浪干扰线与噪点的 PNG Data URI。
func renderArithmeticPNG(expr string) (string, error) {
	img := image.NewRGBA(image.Rect(0, 0, imgWidth, imgHeight))

	// 1. 柔和浅色渐变背景（护眼且适配明暗主题外框）
	bgR := visualRandInt(238, 248)
	bgG := visualRandInt(240, 250)
	bgB := visualRandInt(244, 253)
	for y := 0; y < imgHeight; y++ {
		for x := 0; x < imgWidth; x++ {
			delta := (x + y) / 28
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(max(220, bgR-delta)),
				G: uint8(max(222, bgG-delta/2)),
				B: uint8(max(226, bgB-delta/3)),
				A: 255,
			})
		}
	}

	// 2. 背景噪点（约 70 颗柔和彩点）
	for range 70 {
		nx := visualRandInt(1, imgWidth-2)
		ny := visualRandInt(1, imgHeight-2)
		cr := visualRandInt(150, 215)
		cg := visualRandInt(150, 215)
		cb := visualRandInt(150, 215)
		c := color.RGBA{R: uint8(cr), G: uint8(cg), B: uint8(cb), A: 255}
		img.SetRGBA(nx, ny, c)
		img.SetRGBA(nx+1, ny, c)
	}

	// 3. 绘制带轻微随机旋转、抖动与独立深色配色的字符
	runes := []rune(expr)
	cellW := (imgWidth - 16) / max(1, len(runes))
	for i, ch := range runes {
		bitmap, ok := glyph5x7[ch]
		if !ok {
			continue
		}
		colIdx := visualRandInt(0, len(darkPalette)-1)
		fg := darkPalette[colIdx]
		angleDeg := visualRandInt(-13, 13)
		rad := float64(angleDeg) * math.Pi / 180.0
		cosA, sinA := math.Cos(rad), math.Sin(rad)
		jitterY := visualRandInt(-3, 3)

		centerX := 8.0 + float64(i)*float64(cellW) + float64(cellW)/2.0
		centerY := float64(imgHeight)/2.0 + float64(jitterY)
		scale := 2.75

		for row := 0; row < 7; row++ {
			for col := 0; col < 5; col++ {
				if bitmap[row][col] != '1' {
					continue
				}
				lx := (float64(col) - 2.0) * scale
				ly := (float64(row) - 3.0) * scale
				px := int(math.Round(centerX + lx*cosA - ly*sinA))
				py := int(math.Round(centerY + lx*sinA + ly*cosA))
				// 填充 3x3 像素块使笔画饱满清晰
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						if px+dx >= 0 && px+dx < imgWidth && py+dy >= 0 && py+dy < imgHeight {
							img.SetRGBA(px+dx, py+dy, fg)
						}
					}
				}
			}
		}
	}

	// 4. 3 条柔和波浪干扰线（增加 OCR 难度但不遮挡人类阅读）
	for range 3 {
		amp := visualRandInt(3, 6)
		baseY := visualRandInt(10, imgHeight-10)
		phase := visualRandInt(0, 60)
		freq := 0.05 + float64(amp)*0.005
		cr := visualRandInt(120, 175)
		cg := visualRandInt(130, 185)
		cb := visualRandInt(145, 200)
		lineColor := color.RGBA{R: uint8(cr), G: uint8(cg), B: uint8(cb), A: 255}
		for x := 2; x < imgWidth-2; x++ {
			y := int(math.Round(float64(baseY) + float64(amp)*math.Sin(float64(x)*freq+float64(phase)*0.1)))
			if y >= 1 && y < imgHeight-1 {
				img.SetRGBA(x, y, lineColor)
			}
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

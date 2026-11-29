package capture

import (
	"errors"
	"fmt"
	"image"
	"sync"
	"syscall"
	"unsafe"
)

var (
	modD3D11                      = syscall.NewLazyDLL("d3d11.dll")
	procD3D11CreateDevice         = modD3D11.NewProc("D3D11CreateDevice")
	modUser32DPI                  = syscall.NewLazyDLL("user32.dll")
	procSetProcessDpiAwarenessCtx = modUser32DPI.NewProc("SetProcessDpiAwarenessContext")

	dpiAwarenessOnce sync.Once

	errDXGIAccessLost      = errors.New("dxgi: acesso a duplicacao perdido")
	errDXGIUnsupportedFmt  = errors.New("dxgi: formato de superficie nao suportado (ex: HDR)")
)

const (
	d3dDriverTypeHardware    = 1
	d3d11CreateDeviceBGRA    = 0x20
	d3d11SDKVersion          = 7
	d3d11UsageStaging        = 3
	d3d11CPUAccessRead       = 0x20000
	d3d11MapRead             = 1
	dxgiFormatB8G8R8A8Unorm  = 87
	dxgiFormatB8G8R8A8SRGB   = 91
	dxgiErrorAccessLost      = 0x887A0026
	dxgiErrorWaitTimeout     = 0x887A0027
	dpiAwarenessPerMonitorV2 = ^uintptr(3) // (DPI_AWARENESS_CONTEXT)-4
)

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	iidIDXGIDevice    = guid{0x54ec77fa, 0x1377, 0x44e6, [8]byte{0x8c, 0x32, 0x88, 0xfd, 0x5f, 0x44, 0xc8, 0x4c}}
	iidIDXGIOutput1   = guid{0x00cddea8, 0x939b, 0x4b83, [8]byte{0xa3, 0x40, 0xa6, 0x85, 0x22, 0x66, 0x66, 0xcc}}
	iidID3D11Texture2 = guid{0x6f15aaf2, 0xd208, 0x4e89, [8]byte{0x9a, 0xb4, 0x48, 0x95, 0x35, 0xd3, 0x4f, 0x9c}}
)

// Representacao generica de um objeto COM expondo ponteiros de vtable.
type comObj struct {
	vtbl *[64]uintptr
}

func (o *comObj) release() {
	if o != nil {
		_, _, _ = syscall.SyscallN(o.vtbl[2], uintptr(unsafe.Pointer(o)))
	}
}

func hresultFailed(r1 uintptr) bool {
	return int32(uint32(r1)) < 0
}

type d3d11Texture2DDesc struct {
	Width          uint32
	Height         uint32
	MipLevels      uint32
	ArraySize      uint32
	Format         uint32
	SampleCount    uint32
	SampleQuality  uint32
	Usage          uint32
	BindFlags      uint32
	CPUAccessFlags uint32
	MiscFlags      uint32
}

type d3d11MappedSubresource struct {
	pData      unsafe.Pointer
	RowPitch   uint32
	DepthPitch uint32
}

type dxgiOutduplPointerPos struct {
	X       int32
	Y       int32
	Visible int32
}

type dxgiOutduplFrameInfo struct {
	LastPresentTime           int64
	LastMouseUpdateTime       int64
	AccumulatedFrames         uint32
	RectsCoalesced            int32
	ProtectedContentMaskedOut int32
	PointerPosition           dxgiOutduplPointerPos
	TotalMetadataBufferSize   uint32
	PointerShapeBufferSize    uint32
}

// Configura DPI Awareness Per-Monitor V2 para capturar resolucao nativa em telas com escala (125%/150%).
func ensureDPIAwareness() {
	dpiAwarenessOnce.Do(func() {
		if procSetProcessDpiAwarenessCtx.Find() == nil {
			_, _, _ = procSetProcessDpiAwarenessCtx.Call(dpiAwarenessPerMonitorV2)
		}
	})
}

type dxgiCapturer struct {
	device        *comObj
	deviceCtx     *comObj
	dupl          *comObj
	stagingTex    *comObj
	stagingW      uint32
	stagingH      uint32
	stagingFmt    uint32
	rgba          *image.RGBA
	hasFirstFrame bool
}

func newDXGICapturer(outputIndex uint32) (*dxgiCapturer, error) {
	ensureDPIAwareness()

	if err := procD3D11CreateDevice.Find(); err != nil {
		return nil, fmt.Errorf("d3d11.dll indisponivel: %w", err)
	}

	featureLevels := []uint32{0xb100, 0xb000, 0xa100, 0xa000} // 11.1, 11.0, 10.1, 10.0
	var (
		device        *comObj
		deviceCtx     *comObj
		selectedLevel uint32
	)

	r1, _, _ := procD3D11CreateDevice.Call(
		0,
		d3dDriverTypeHardware,
		0,
		d3d11CreateDeviceBGRA,
		uintptr(unsafe.Pointer(&featureLevels[0])),
		uintptr(len(featureLevels)),
		d3d11SDKVersion,
		uintptr(unsafe.Pointer(&device)),
		uintptr(unsafe.Pointer(&selectedLevel)),
		uintptr(unsafe.Pointer(&deviceCtx)),
	)
	if hresultFailed(r1) || device == nil || deviceCtx == nil {
		return nil, fmt.Errorf("D3D11CreateDevice falhou: 0x%08X", uint32(r1))
	}

	cleanupOnErr := true
	defer func() {
		if cleanupOnErr {
			deviceCtx.release()
			device.release()
		}
	}()

	// ID3D11Device::QueryInterface -> IDXGIDevice (slot 0)
	var dxgiDevice *comObj
	r1, _, _ = syscall.SyscallN(
		device.vtbl[0],
		uintptr(unsafe.Pointer(device)),
		uintptr(unsafe.Pointer(&iidIDXGIDevice)),
		uintptr(unsafe.Pointer(&dxgiDevice)),
	)
	if hresultFailed(r1) || dxgiDevice == nil {
		return nil, fmt.Errorf("QueryInterface(IDXGIDevice) falhou: 0x%08X", uint32(r1))
	}
	defer dxgiDevice.release()

	// IDXGIDevice::GetAdapter (slot 7)
	var adapter *comObj
	r1, _, _ = syscall.SyscallN(
		dxgiDevice.vtbl[7],
		uintptr(unsafe.Pointer(dxgiDevice)),
		uintptr(unsafe.Pointer(&adapter)),
	)
	if hresultFailed(r1) || adapter == nil {
		return nil, fmt.Errorf("GetAdapter falhou: 0x%08X", uint32(r1))
	}
	defer adapter.release()

	// IDXGIAdapter::EnumOutputs (slot 7)
	var output *comObj
	r1, _, _ = syscall.SyscallN(
		adapter.vtbl[7],
		uintptr(unsafe.Pointer(adapter)),
		uintptr(outputIndex),
		uintptr(unsafe.Pointer(&output)),
	)
	if hresultFailed(r1) || output == nil {
		return nil, fmt.Errorf("EnumOutputs(%d) falhou: 0x%08X", outputIndex, uint32(r1))
	}
	defer output.release()

	// IDXGIOutput::QueryInterface -> IDXGIOutput1 (slot 0)
	var output1 *comObj
	r1, _, _ = syscall.SyscallN(
		output.vtbl[0],
		uintptr(unsafe.Pointer(output)),
		uintptr(unsafe.Pointer(&iidIDXGIOutput1)),
		uintptr(unsafe.Pointer(&output1)),
	)
	if hresultFailed(r1) || output1 == nil {
		return nil, fmt.Errorf("QueryInterface(IDXGIOutput1) falhou: 0x%08X", uint32(r1))
	}
	defer output1.release()

	// IDXGIOutput1::DuplicateOutput (slot 22)
	var dupl *comObj
	r1, _, _ = syscall.SyscallN(
		output1.vtbl[22],
		uintptr(unsafe.Pointer(output1)),
		uintptr(unsafe.Pointer(device)),
		uintptr(unsafe.Pointer(&dupl)),
	)
	if hresultFailed(r1) || dupl == nil {
		return nil, fmt.Errorf("DuplicateOutput falhou: 0x%08X", uint32(r1))
	}

	cleanupOnErr = false
	return &dxgiCapturer{
		device:    device,
		deviceCtx: deviceCtx,
		dupl:      dupl,
	}, nil
}

func (d *dxgiCapturer) ensureStagingTexture(srcDesc d3d11Texture2DDesc) error {
	if d.stagingTex != nil &&
		d.stagingW == srcDesc.Width &&
		d.stagingH == srcDesc.Height &&
		d.stagingFmt == srcDesc.Format {
		return nil
	}

	if d.stagingTex != nil {
		d.stagingTex.release()
		d.stagingTex = nil
	}

	stagingDesc := d3d11Texture2DDesc{
		Width:          srcDesc.Width,
		Height:         srcDesc.Height,
		MipLevels:      1,
		ArraySize:      1,
		Format:         srcDesc.Format,
		SampleCount:    1,
		SampleQuality:  0,
		Usage:          d3d11UsageStaging,
		BindFlags:      0,
		CPUAccessFlags: d3d11CPUAccessRead,
		MiscFlags:      0,
	}

	// ID3D11Device::CreateTexture2D (slot 5)
	var tex *comObj
	r1, _, _ := syscall.SyscallN(
		d.device.vtbl[5],
		uintptr(unsafe.Pointer(d.device)),
		uintptr(unsafe.Pointer(&stagingDesc)),
		0,
		uintptr(unsafe.Pointer(&tex)),
	)
	if hresultFailed(r1) || tex == nil {
		return fmt.Errorf("CreateTexture2D staging falhou: 0x%08X", uint32(r1))
	}

	d.stagingTex = tex
	d.stagingW = srcDesc.Width
	d.stagingH = srcDesc.Height
	d.stagingFmt = srcDesc.Format
	d.rgba = image.NewRGBA(image.Rect(0, 0, int(srcDesc.Width), int(srcDesc.Height)))
	return nil
}

// AcquireFrame aguarda um novo quadro da GPU. Retorna changed=false se a tela permaneceu estatica.
func (d *dxgiCapturer) AcquireFrame(timeoutMs uint32) (*image.RGBA, bool, error) {
	if d.dupl == nil {
		return nil, false, errDXGIAccessLost
	}

	var (
		frameInfo dxgiOutduplFrameInfo
		resource  *comObj
	)

	// IDXGIOutputDuplication::AcquireNextFrame (slot 8)
	r1, _, _ := syscall.SyscallN(
		d.dupl.vtbl[8],
		uintptr(unsafe.Pointer(d.dupl)),
		uintptr(timeoutMs),
		uintptr(unsafe.Pointer(&frameInfo)),
		uintptr(unsafe.Pointer(&resource)),
	)

	hr := uint32(r1)
	if hr == dxgiErrorWaitTimeout {
		return nil, false, nil
	}
	if hr == dxgiErrorAccessLost {
		return nil, false, errDXGIAccessLost
	}
	if hresultFailed(r1) || resource == nil {
		return nil, false, fmt.Errorf("AcquireNextFrame falhou: 0x%08X", hr)
	}

	// Libera o quadro na GPU ao final da copia para permitir que o DWM continue compondo frames.
	defer func() {
		resource.release()
		_, _, _ = syscall.SyscallN(d.dupl.vtbl[14], uintptr(unsafe.Pointer(d.dupl))) // ReleaseFrame
	}()

	// Ignora eventos compostos apenas por movimento do cursor hardware apos o primeiro quadro valido.
	if frameInfo.LastPresentTime == 0 && d.hasFirstFrame {
		return nil, false, nil
	}

	// IDXGIResource::QueryInterface -> ID3D11Texture2D (slot 0)
	var desktopTex *comObj
	r1, _, _ = syscall.SyscallN(
		resource.vtbl[0],
		uintptr(unsafe.Pointer(resource)),
		uintptr(unsafe.Pointer(&iidID3D11Texture2)),
		uintptr(unsafe.Pointer(&desktopTex)),
	)
	if hresultFailed(r1) || desktopTex == nil {
		return nil, false, fmt.Errorf("QueryInterface(ID3D11Texture2D) falhou: 0x%08X", uint32(r1))
	}
	defer desktopTex.release()

	// ID3D11Texture2D::GetDesc (slot 10)
	var desc d3d11Texture2DDesc
	_, _, _ = syscall.SyscallN(
		desktopTex.vtbl[10],
		uintptr(unsafe.Pointer(desktopTex)),
		uintptr(unsafe.Pointer(&desc)),
	)

	if desc.Format != dxgiFormatB8G8R8A8Unorm && desc.Format != dxgiFormatB8G8R8A8SRGB {
		return nil, false, errDXGIUnsupportedFmt
	}

	if err := d.ensureStagingTexture(desc); err != nil {
		return nil, false, err
	}

	// ID3D11DeviceContext::CopyResource (slot 47)
	_, _, _ = syscall.SyscallN(
		d.deviceCtx.vtbl[47],
		uintptr(unsafe.Pointer(d.deviceCtx)),
		uintptr(unsafe.Pointer(d.stagingTex)),
		uintptr(unsafe.Pointer(desktopTex)),
	)

	// ID3D11DeviceContext::Map (slot 14)
	var mapped d3d11MappedSubresource
	r1, _, _ = syscall.SyscallN(
		d.deviceCtx.vtbl[14],
		uintptr(unsafe.Pointer(d.deviceCtx)),
		uintptr(unsafe.Pointer(d.stagingTex)),
		0,
		d3d11MapRead,
		0,
		uintptr(unsafe.Pointer(&mapped)),
	)
	if hresultFailed(r1) || mapped.pData == nil {
		return nil, false, fmt.Errorf("ID3D11DeviceContext::Map falhou: 0x%08X", uint32(r1))
	}

	// ID3D11DeviceContext::Unmap (slot 15)
	defer func() {
		_, _, _ = syscall.SyscallN(
			d.deviceCtx.vtbl[15],
			uintptr(unsafe.Pointer(d.deviceCtx)),
			uintptr(unsafe.Pointer(d.stagingTex)),
			0,
		)
	}()

	width := int(desc.Width)
	height := int(desc.Height)
	srcStride := int(mapped.RowPitch)
	src := unsafe.Slice((*byte)(mapped.pData), srcStride*height)
	dst := d.rgba.Pix
	dstStride := d.rgba.Stride

	// Converte BGRA (DXGI) para RGBA (Go image.RGBA) reutilizando o buffer alocado.
	for y := 0; y < height; y++ {
		sRow := src[y*srcStride : y*srcStride+width*4]
		dRow := dst[y*dstStride : y*dstStride+width*4]
		for x := 0; x < width*4; x += 4 {
			dRow[x] = sRow[x+2]
			dRow[x+1] = sRow[x+1]
			dRow[x+2] = sRow[x]
			dRow[x+3] = 255
		}
	}

	d.hasFirstFrame = true
	return d.rgba, true, nil
}

func (d *dxgiCapturer) Close() {
	if d.stagingTex != nil {
		d.stagingTex.release()
		d.stagingTex = nil
	}
	if d.dupl != nil {
		d.dupl.release()
		d.dupl = nil
	}
	if d.deviceCtx != nil {
		d.deviceCtx.release()
		d.deviceCtx = nil
	}
	if d.device != nil {
		d.device.release()
		d.device = nil
	}
	d.rgba = nil
	d.hasFirstFrame = false
}
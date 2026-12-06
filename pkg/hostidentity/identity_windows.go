package hostidentity

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/crypto/bcrypt"
)

type Identity struct {
	HostID    string `json:"hostId"`
	Token     string `json:"token"`
	SenhaHash string `json:"senhaHash,omitempty"`
}

type dataBlob struct {
	byteCount uint32
	data      *byte
}

var (
	crypt32                  = syscall.NewLazyDLL("crypt32.dll")
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	procCryptProtectData     = crypt32.NewProc("CryptProtectData")
	procCryptUnprotectData   = crypt32.NewProc("CryptUnprotectData")
	procLocalFree            = kernel32.NewProc("LocalFree")
	cryptProtectUIForbidden  = uintptr(0x1)
)

// HashSenha gera um hash bcrypt da senha em texto plano.
func HashSenha(senha string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(senha), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("gerar hash da senha: %w", err)
	}
	return string(hash), nil
}

// VerificarSenha compara uma senha em texto plano com um hash bcrypt armazenado.
func VerificarSenha(senha, hash string) error {
	if hash == "" {
		return fmt.Errorf("hash de senha não configurado")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(senha)); err != nil {
		return fmt.Errorf("senha incorreta: %w", err)
	}
	return nil
}

func Load() (Identity, error) {
	var identity Identity
	path, err := identityPath()
	if err != nil {
		return identity, err
	}

	ciphertext, err := os.ReadFile(path)
	if err != nil {
		return identity, err
	}
	plaintext, err := unprotect(ciphertext)
	if err != nil {
		return identity, fmt.Errorf("descriptografar identidade do host: %w", err)
	}
	if err := json.Unmarshal(plaintext, &identity); err != nil {
		return identity, fmt.Errorf("ler identidade do host: %w", err)
	}
	if identity.HostID == "" || identity.Token == "" {
		return Identity{}, fmt.Errorf("identidade local incompleta")
	}
	return identity, nil
}

func Save(identity Identity) error {
	if identity.HostID == "" || identity.Token == "" {
		return fmt.Errorf("ID e token do host são obrigatórios")
	}
	plaintext, err := json.Marshal(identity)
	if err != nil {
		return fmt.Errorf("serializar identidade do host: %w", err)
	}
	ciphertext, err := protect(plaintext)
	if err != nil {
		return fmt.Errorf("proteger identidade do host: %w", err)
	}

	path, err := identityPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("criar pasta de identidade do host: %w", err)
	}
	tempPath := path + ".tmp"
	if err := os.WriteFile(tempPath, ciphertext, 0600); err != nil {
		return fmt.Errorf("gravar identidade protegida: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("salvar identidade protegida: %w", err)
	}
	return nil
}

func identityPath() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("localizar pasta local do usuário: %w", err)
	}
	return filepath.Join(base, "BipConnect", "host-identity.dat"), nil
}

func protect(plaintext []byte) ([]byte, error) {
	return transform(plaintext, procCryptProtectData, false)
}

func unprotect(ciphertext []byte) ([]byte, error) {
	return transform(ciphertext, procCryptUnprotectData, true)
}

func transform(input []byte, procedure *syscall.LazyProc, unprotect bool) ([]byte, error) {
	if len(input) == 0 {
		return nil, fmt.Errorf("dados vazios")
	}
	inputBlob := dataBlob{byteCount: uint32(len(input)), data: &input[0]}
	var outputBlob dataBlob
	var result uintptr
	var callErr error
	if unprotect {
		result, _, callErr = procedure.Call(
			uintptr(unsafe.Pointer(&inputBlob)), 0, 0, 0, 0,
			cryptProtectUIForbidden, uintptr(unsafe.Pointer(&outputBlob)),
		)
	} else {
		result, _, callErr = procedure.Call(
			uintptr(unsafe.Pointer(&inputBlob)), 0, 0, 0, 0,
			cryptProtectUIForbidden, uintptr(unsafe.Pointer(&outputBlob)),
		)
	}
	runtime.KeepAlive(input)
	if result == 0 {
		return nil, callErr
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(outputBlob.data)))
	return append([]byte(nil), unsafe.Slice(outputBlob.data, int(outputBlob.byteCount))...), nil
}
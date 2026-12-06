package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"

	"github.com/DevMiguelOliveira/bip-connect/controller-app/pkg/users"
)

// AuthResult é o retorno da operação de autenticação.
type AuthResult struct {
	Token      string   `json:"token"`
	Nome       string   `json:"nome"`
	Role       string   `json:"role"`
	Login      string   `json:"login"`
	Permissoes []string `json:"permissoes"` // ex: ["visual", "controle", "arquivos"]
}

// UsuarioDTO representa um usuário para exposição ao frontend (sem senha).
type UsuarioDTO struct {
	ID        string   `json:"id"`
	Login     string   `json:"login"`
	Nome      string   `json:"nome"`
	Role      string   `json:"role"`
	Ativo     bool     `json:"ativo"`
	Permissoes []string `json:"permissoes"` // ex: ["visual", "controle", "arquivos"]
}

// NovoUsuarioDTO representa os dados para criação de usuário.
type NovoUsuarioDTO struct {
	Login     string   `json:"login"`
	Nome      string   `json:"nome"`
	Role      string   `json:"role"` // "admin" ou "operador"
	Senha     string   `json:"senha"`
	Permissoes []string `json:"permissoes,omitempty"`
}

// AuthService gerencia autenticação e contas de administrador.
type AuthService struct {
	gerente *users.Gerente
	sessoes map[string]*users.Usuario // key = token
	mu      sync.RWMutex
}

// NovoAuthService inicializa o serviço de autenticação.
func NovoAuthService(diretorioUsuarios string) (*AuthService, error) {
	gerente, err := users.NovoGerente(diretorioUsuarios)
	if err != nil {
		return nil, fmt.Errorf("inicializar gerente de usuários: %w", err)
	}

	return &AuthService{
		gerente: gerente,
		sessoes: make(map[string]*users.Usuario),
	}, nil
}

// Login autentica um usuário e retorna um token de sessão.
func (s *AuthService) Login(login, senha string) (AuthResult, error) {
	u, err := s.gerente.Autentica(login, senha)
	if err != nil {
		return AuthResult{}, err
	}

	token, err := gerarToken()
	if err != nil {
		return AuthResult{}, fmt.Errorf("gerar token de sessão: %w", err)
	}
	s.mu.Lock()
	s.sessoes[token] = u
	s.mu.Unlock()

	return AuthResult{
		Token:      token,
		Nome:       u.Nome,
		Role:       u.Role,
		Login:      u.Login,
		Permissoes: u.Permissoes,
	}, nil
}

// Logout encerra uma sessão pelo token.
func (s *AuthService) Logout(token string) {
	s.mu.Lock()
	delete(s.sessoes, token)
	s.mu.Unlock()
}

// ValidarToken verifica se um token é válido e retorna o usuário associado.
func (s *AuthService) ValidarToken(token string) (*users.Usuario, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.sessoes[token]
	return u, ok
}

// VerificarSenha confere se a senha informada confere com o hash armazenado do usuário.
func (s *AuthService) VerificarSenha(login, senha string) (bool, error) {
	g := s.gerente
	u, err := g.Autentica(login, senha)
	if err != nil {
		if errors.Is(err, users.ErrSenhaInvalida) || errors.Is(err, users.ErrUsuarioNaoEncontrado) {
			return false, nil
		}
		return false, err
	}
	return u != nil && u.Ativo, nil
}

// ListarUsuarios retorna todos os usuários para administração.
func (s *AuthService) ListarUsuarios() []UsuarioDTO {
	usuarios := s.gerente.Listar()
	dto := make([]UsuarioDTO, 0, len(usuarios))
	for _, u := range usuarios {
		dto = append(dto, UsuarioDTO{
			ID:         u.ID,
			Login:      u.Login,
			Nome:       u.Nome,
			Role:       u.Role,
			Ativo:      u.Ativo,
			Permissoes: u.Permissoes,
		})
	}
	return dto
}

// CriarUsuario cria um novo usuário administrador/operador.
func (s *AuthService) CriarUsuario(dto NovoUsuarioDTO) (UsuarioDTO, error) {
	u, err := s.gerente.Criar(dto.Login, dto.Nome, dto.Role, dto.Senha, dto.Permissoes...)
	if err != nil {
		return UsuarioDTO{}, err
	}
	return UsuarioDTO{
		ID:         u.ID,
		Login:      u.Login,
		Nome:       u.Nome,
		Role:       u.Role,
		Ativo:      u.Ativo,
		Permissoes: u.Permissoes,
	}, nil
}

// AtualizarPermissoesUsuario altera as permissões de um usuário.
func (s *AuthService) AtualizarPermissoesUsuario(login string, permissoes []string) error {
	return s.gerente.AtualizarPermissoes(login, permissoes)
}

// AtualizarRoleUsuario altera o papel de um usuário.
func (s *AuthService) AtualizarRoleUsuario(login, role string) error {
	return s.gerente.AtualizarRole(login, role)
}

// AtivarDesativarUsuario altera o status ativo de um usuário.
func (s *AuthService) AtivarDesativarUsuario(login string, ativo bool) error {
	return s.gerente.AtivarDesativa(login, ativo)
}

// RemoverUsuario exclui um usuário.
func (s *AuthService) RemoverUsuario(login string) error {
	return s.gerente.Remover(login)
}

// RedefinirSenha altera a senha de um usuário existente.
func (s *AuthService) RedefinirSenha(login, novaSenha string) error {
	return s.gerente.RedefinirSenha(login, novaSenha)
}

// gerarToken cria um token de sessão aleatório (256 bits).
// Falha com erro se crypto/rand estiver indisponível: nunca gera token previsível como fallback.
func gerarToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("crypto/rand indisponível: %w", err)
	}
	return hex.EncodeToString(b), nil
}

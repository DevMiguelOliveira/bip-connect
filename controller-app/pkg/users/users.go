// Package users gerencia contas de administrador do painel Bip Connect.
// Os usuários são persistidos em um arquivo JSON local e as senhas são
// protegidas com bcrypt (custo 12). Um usuário administrador padrão é
// criado automaticamente se nenhum usuário existir.
package users

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

// ErrUsuarioNaoEncontrado é retornado quando o usuário não existe.
var ErrUsuarioNaoEncontrado = errors.New("usuário não encontrado")

// ErrSenhaInvalida é retornado quando a senha não confere.
var ErrSenhaInvalida = errors.New("senha inválida")

// defaultLogin define o login sugerido para o primeiro administrador (apenas exibição/documentação).
// A senha nunca é embarcada no código: deve ser fornecida via variáveis de ambiente
// BIP_ADMIN_LOGIN e BIP_ADMIN_SENHA na primeira execução, ou definida pelo próprio administrador.
const (
	defaultLogin = "admin"
	defaultNome  = "Administrador"
	defaultRole  = "admin"
	usuariosFile = "usuarios.json"
)

// Usuario representa uma conta de administrador.
type Usuario struct {
	ID         string   `json:"id"`
	Login      string   `json:"login"`
	Nome       string   `json:"nome"`
	Role       string   `json:"role"` // "admin" ou "operador"
	Ativo      bool     `json:"ativo"`
	Permissoes []string `json:"permissoes"` // ex: ["visual", "controle", "arquivos"]
	SenhaHash  string   `json:"-"`          // não serializado
}

// usuarioPersistido representa a forma serializada em disco.
type usuarioPersistido struct {
	ID        string   `json:"id"`
	Login     string   `json:"login"`
	Nome      string   `json:"nome"`
	Role      string   `json:"role"`
	Ativo     bool     `json:"ativo"`
	Permissoes []string `json:"permissoes"`
	SenhaHash string   `json:"senha_hash"`
}

// Gerente gerencia o armazenamento e autenticação de usuários.
type Gerente struct {
	mu       sync.RWMutex
	usuarios map[string]*Usuario // key = login
	arquivo  string
}

// NovoGerente cria um gerente carregando usuários do arquivo JSON.
// Se não houver usuários, cria o administrador padrão.
func NovoGerente(diretorio string) (*Gerente, error) {
	if err := os.MkdirAll(diretorio, 0o700); err != nil {
		return nil, fmt.Errorf("criar diretório de usuários: %w", err)
	}

	arquivo := filepath.Join(diretorio, usuariosFile)
	g := &Gerente{
		usuarios: make(map[string]*Usuario),
		arquivo:  arquivo,
	}

	if err := g.carregar(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("carregar usuários: %w", err)
	}

	if len(g.usuarios) == 0 {
		if err := g.criarAdminSeConfigurado(); err != nil {
			return nil, fmt.Errorf("criar admin inicial: %w", err)
		}
	}

	return g, nil
}

// carregar lê os usuários do arquivo JSON.
func (g *Gerente) carregar() error {
	data, err := os.ReadFile(g.arquivo)
	if err != nil {
		return err
	}

	var pers []usuarioPersistido
	if err := json.Unmarshal(data, &pers); err != nil {
		return fmt.Errorf("decodificar usuários: %w", err)
	}

	for _, p := range pers {
		g.usuarios[p.Login] = &Usuario{
			ID:         p.ID,
			Login:      p.Login,
			Nome:       p.Nome,
			Role:       p.Role,
			Ativo:      p.Ativo,
			Permissoes: p.Permissoes,
			SenhaHash:  p.SenhaHash,
		}
	}
	return nil
}

// persist gravar todos os usuários no arquivo JSON.
func (g *Gerente) persist() error {
	pers := make([]usuarioPersistido, 0, len(g.usuarios))
	for _, u := range g.usuarios {
		pers = append(pers, usuarioPersistido{
			ID:         u.ID,
			Login:      u.Login,
			Nome:       u.Nome,
			Role:       u.Role,
			Ativo:      u.Ativo,
			Permissoes: u.Permissoes,
			SenhaHash:  u.SenhaHash,
		})
	}

	data, err := json.MarshalIndent(pers, "", "  ")
	if err != nil {
		return fmt.Errorf("codificar usuários: %w", err)
	}

	if err := os.WriteFile(g.arquivo, data, 0o600); err != nil {
		return fmt.Errorf("gravar usuários: %w", err)
	}
	return nil
}

// criarAdminSeConfigurado cria o administrador inicial apenas quando as credenciais
// foram fornecidas explicitamente via variáveis de ambiente BIP_ADMIN_LOGIN e
// BIP_ADMIN_SENHA. Nunca embarca uma senha fixa no código.
func (g *Gerente) criarAdminSeConfigurado() error {
	login := strings.TrimSpace(os.Getenv("BIP_ADMIN_LOGIN"))
	senha := os.Getenv("BIP_ADMIN_SENHA")
	if login == "" || senha == "" {
		// Nenhuma credencial configurada: inicia sem usuários. O primeiro admin
		// deve ser criado pelo próprio responsável na instalação.
		return nil
	}

	if _, err := g.Criar(login, defaultNome, defaultRole, senha); err != nil {
		return fmt.Errorf("criar admin inicial: %w", err)
	}
	return nil
}

// novoID gera um identificador curto aleatório.
func novoID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		// fallback improvável
		return fmt.Sprintf("%d", os.Getpid())
	}
	return fmt.Sprintf("%x", b)
}

// Autentica valida login e senha. Retorna o usuário se bem-sucedido.
func (g *Gerente) Autentica(login, senha string) (*Usuario, error) {
	g.mu.RLock()
	u, ok := g.usuarios[login]
	g.mu.RUnlock()

	if !ok {
		return nil, ErrUsuarioNaoEncontrado
	}
	if !u.Ativo {
		return nil, errors.New("usuário inativo")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(u.SenhaHash), []byte(senha)); err != nil {
		return nil, ErrSenhaInvalida
	}

	return u, nil
}

// Listar retorna todos os usuários (sem hashes de senha).
func (g *Gerente) Listar() []Usuario {
	g.mu.RLock()
	defer g.mu.RUnlock()

	lista := make([]Usuario, 0, len(g.usuarios))
	for _, u := range g.usuarios {
		lista = append(lista, *u)
	}
	return lista
}

// Criar adiciona um novo usuário.
func (g *Gerente) Criar(login, nome, role, senha string, permissoes ...string) (*Usuario, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if _, exists := g.usuarios[login]; exists {
		return nil, errors.New("login já existe")
	}

	if role != "admin" && role != "operador" {
		return nil, errors.New("role inválida: use 'admin' ou 'operador'")
	}

	// Define permissões padrão por role se não informado
	if len(permissoes) == 0 {
		if role == "admin" {
			permissoes = []string{"visual", "controle", "arquivos"}
		} else {
			permissoes = []string{"visual", "controle"}
		}
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(senha), 12)
	if err != nil {
		return nil, fmt.Errorf("gerar hash da senha: %w", err)
	}

	u := &Usuario{
		ID:         novoID(),
		Login:      login,
		Nome:       nome,
		Role:       role,
		Ativo:      true,
		Permissoes: permissoes,
		SenhaHash:  string(hash),
	}
	g.usuarios[login] = u

	if err := g.persist(); err != nil {
		delete(g.usuarios, login)
		return nil, fmt.Errorf("persistir usuário: %w", err)
	}

	return u, nil
}

// AtualizarPermissoes altera as permissões de um usuário existente.
func (g *Gerente) AtualizarPermissoes(login string, permissoes []string) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	u, ok := g.usuarios[login]
	if !ok {
		return ErrUsuarioNaoEncontrado
	}

	u.Permissoes = permissoes
	return g.persist()
}

// TemPermissao verifica se o usuário possui uma permissão específica.
func (u *Usuario) TemPermissao(permissao string) bool {
	for _, p := range u.Permissoes {
		if p == permissao {
			return true
		}
	}
	return false
}

// AtualizarRole altera o papel de um usuário existente.
func (g *Gerente) AtualizarRole(login, role string) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	u, ok := g.usuarios[login]
	if !ok {
		return ErrUsuarioNaoEncontrado
	}

	if role != "admin" && role != "operador" {
		return errors.New("role inválida: use 'admin' ou 'operador'")
	}

	u.Role = role
	return g.persist()
}

// AtivarDesativa altera o status ativo de um usuário.
func (g *Gerente) AtivarDesativa(login string, ativo bool) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	u, ok := g.usuarios[login]
	if !ok {
		return ErrUsuarioNaoEncontrado
	}

	u.Ativo = ativo
	return g.persist()
}

// RedefinirSenha altera a senha de um usuário.
func (g *Gerente) RedefinirSenha(login, novaSenha string) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	u, ok := g.usuarios[login]
	if !ok {
		return ErrUsuarioNaoEncontrado
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(novaSenha), 12)
	if err != nil {
		return fmt.Errorf("gerar hash da nova senha: %w", err)
	}

	u.SenhaHash = string(hash)
	return g.persist()
}

// Remover exclui um usuário pelo login.
func (g *Gerente) Remover(login string) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if _, ok := g.usuarios[login]; !ok {
		return ErrUsuarioNaoEncontrado
	}

	// Não permite remover o último admin ativo.
	if g.usuarios[login].Role == "admin" && g.usuarios[login].Ativo {
		adminsAtivos := 0
		for _, u := range g.usuarios {
			if u.Role == "admin" && u.Ativo {
				adminsAtivos++
			}
		}
		if adminsAtivos <= 1 {
			return errors.New("não é possível remover o único administrador ativo")
		}
	}

	delete(g.usuarios, login)
	return g.persist()
}

// DefaultLogin retorna o login sugerido para o primeiro administrador (apenas documentação/exibição).
func DefaultLogin() string {
	return defaultLogin
}

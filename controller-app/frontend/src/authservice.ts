// Camada de compatibilidade: expõe as funções de autenticação geradas pelo Wails
// (em bindings/github.com/DevMiguelOliveira/bip-connect/controller-app/authservice.ts)
// através de um objeto authService, mantendo os imports dos componentes funcionando.
// Este arquivo fica fora de bindings/ porque o Wails roda `generate bindings -clean=true`
// a cada build e apagaria qualquer conteúdo dentro desse diretório.
import * as AuthService from "./bindings/github.com/DevMiguelOliveira/bip-connect/controller-app/authservice.ts";
import type {
  AuthResult,
  NovoUsuarioDTO,
  UsuarioDTO,
} from "../bindings/github.com/DevMiguelOliveira/bip-connect/controller-app/models.ts";

export const authService = {
  Login: (login: string, senha: string) => AuthService.Login(login, senha),
  ListarUsuarios: () => AuthService.ListarUsuarios(),
  CriarUsuario: (dto: NovoUsuarioDTO) => AuthService.CriarUsuario(dto),
  AtualizarPermissoesUsuario: (login: string, permissoes: string[] | null) =>
    AuthService.AtualizarPermissoesUsuario(login, permissoes),
  AtualizarRoleUsuario: (login: string, role: string) =>
    AuthService.AtualizarRoleUsuario(login, role),
  AtivarDesativarUsuario: (login: string, ativo: boolean) =>
    AuthService.AtivarDesativarUsuario(login, ativo),
  RedefinirSenha: (login: string, novaSenha: string) =>
    AuthService.RedefinirSenha(login, novaSenha),
  VerificarSenha: (login: string, senha: string) =>
    AuthService.VerificarSenha(login, senha),
  RemoverUsuario: (login: string) => AuthService.RemoverUsuario(login),
  ValidarToken: (token: string) => AuthService.ValidarToken(token),
  Logout: (token: string) => AuthService.Logout(token),
};

export type { AuthResult, NovoUsuarioDTO, UsuarioDTO };

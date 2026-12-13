import { Component, effect, inject, signal } from '@angular/core';
import {
  FormField,
  FormRoot,
  email,
  form,
  maxLength,
  minLength,
  pattern,
  required,
  validate,
} from '@angular/forms/signals';
import { Router } from '@angular/router';

import { AuthStore } from '../../core/auth/auth-store';
import { RUNTIME_CONFIG } from '../../core/config';
import { QrCode } from '../../shared/qr-code';
import { Sello } from '../../shared/sello';

const CODE = /^\d{6}$/;
// Política del user pool (serverless.yml): 14+, mayúscula, minúscula, número y símbolo
const POLICY = /^(?=.*[a-z])(?=.*[A-Z])(?=.*\d)(?=.*[^A-Za-z0-9]).{14,}$/;

@Component({
  selector: 'app-login',
  imports: [FormField, FormRoot, QrCode, Sello],
  templateUrl: './login.html',
})
export class Login {
  protected readonly auth = inject(AuthStore);
  protected readonly stage = inject(RUNTIME_CONFIG).stage;
  private readonly router = inject(Router);

  protected readonly credentials = form(
    signal({ email: '', password: '' }),
    (p) => {
      required(p.email, { message: 'Escribe tu correo' });
      email(p.email, { message: 'El correo no es válido' });
      required(p.password, { message: 'Escribe tu contraseña' });
    },
    {
      submission: {
        action: async (f) => {
          const v = f().value();
          await this.auth.signIn(v.email, v.password);
          return undefined;
        },
      },
    },
  );

  protected readonly newPassword = form(
    signal({ password: '', repeat: '' }),
    (p) => {
      required(p.password, { message: 'Escribe la contraseña nueva' });
      minLength(p.password, 14, { message: 'Mínimo 14 caracteres' });
      pattern(p.password, POLICY, { message: 'Usa mayúsculas, minúsculas, números y símbolos' });
      validate(p.repeat, ({ value, valueOf }) =>
        value() === valueOf(p.password)
          ? undefined
          : { kind: 'mismatch', message: 'Las contraseñas no coinciden' },
      );
    },
    {
      submission: {
        action: async (f) => {
          await this.auth.confirm(f().value().password);
          return undefined;
        },
      },
    },
  );

  protected readonly code = form(
    signal({ code: '' }),
    (p) => {
      required(p.code, { message: 'Escribe el código de 6 dígitos' });
      pattern(p.code, CODE, { message: 'El código tiene 6 dígitos' });
      maxLength(p.code, 6);
    },
    {
      submission: {
        action: async (f) => {
          await this.auth.confirm(f().value().code);
          return undefined;
        },
      },
    },
  );

  constructor() {
    // Al cambiar de paso se limpia el código; al terminar se entra a la consola
    effect(() => {
      const s = this.auth.state();
      this.code.code().value.set('');
      if (s.kind === 'signedIn') {
        void this.router.navigateByUrl('/');
      }
    });
  }
}

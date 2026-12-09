import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';

import { CONFIG, FakeAuthGateway } from '../../../testing/fakes';
import { AuthGateway } from '../../core/auth/auth-gateway';
import { RUNTIME_CONFIG } from '../../core/config';
import { Login } from './login';

describe('Login', () => {
  let gw: FakeAuthGateway;

  async function render() {
    const fixture = TestBed.createComponent(Login);
    await fixture.whenStable();
    return fixture;
  }

  function type(el: HTMLElement, selector: string, value: string): void {
    const input = el.querySelector<HTMLInputElement>(selector)!;
    input.value = value;
    input.dispatchEvent(new Event('input'));
  }

  async function submit(fixture: Awaited<ReturnType<typeof render>>): Promise<void> {
    fixture.nativeElement
      .querySelector('form')
      .dispatchEvent(new Event('submit', { cancelable: true }));
    await fixture.whenStable();
    await new Promise((r) => setTimeout(r));
    await fixture.whenStable();
  }

  beforeEach(() => {
    gw = new FakeAuthGateway();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        { provide: AuthGateway, useValue: gw },
        { provide: RUNTIME_CONFIG, useValue: CONFIG },
      ],
    });
  });

  it('no envía un formulario inválido', async () => {
    const f = await render();
    await submit(f);
    expect(gw.calls).toEqual([]);
    expect(f.nativeElement.textContent).toContain('Escribe tu correo');
  });

  it('correo y contraseña → alta de TOTP con la clave visible → sesión', async () => {
    gw.steps = [
      {
        kind: 'totpSetup',
        secret: 'JBSWY3DPEHPK3PXP',
        uri: 'otpauth://totp/x?secret=JBSWY3DPEHPK3PXP',
      },
      { kind: 'done' },
    ];
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    const f = await render();
    const el: HTMLElement = f.nativeElement;
    type(el, '#email', 'ana@example.com');
    type(el, '#password', 'Contraseña#Larga2026');
    await submit(f);
    expect(gw.calls).toEqual(['signIn:ana@example.com']);
    expect(el.textContent).toContain('Activa el segundo factor');
    expect(el.querySelector('.secret')?.textContent).toBe('JBSWY3DPEHPK3PXP');

    type(el, '#code', '12345'); // 5 dígitos: no se envía
    await submit(f);
    expect(gw.calls).toHaveLength(1);
    type(el, '#code', '123456');
    await submit(f);
    expect(gw.calls.at(-1)).toBe('confirm:123456');
    expect(navigate).toHaveBeenCalledWith('/');
  });

  it('contraseña nueva: exige la política y que coincidan', async () => {
    gw.steps = [{ kind: 'newPassword' }, { kind: 'totpCode' }];
    const f = await render();
    const el: HTMLElement = f.nativeElement;
    type(el, '#email', 'ana@example.com');
    type(el, '#password', 'temporal');
    await submit(f);
    type(el, '#pw', 'corta');
    type(el, '#pw2', 'corta');
    await submit(f);
    expect(gw.calls).toHaveLength(1);
    type(el, '#pw', 'Contraseña#Larga2026');
    type(el, '#pw2', 'Contraseña#Larga2027');
    await submit(f);
    expect(gw.calls).toHaveLength(1);
    expect(el.textContent).toContain('no coinciden');
    type(el, '#pw2', 'Contraseña#Larga2026');
    await submit(f);
    expect(gw.calls.at(-1)).toBe('confirm:Contraseña#Larga2026');
    expect(el.textContent).toContain('Código de verificación');
  });

  it('muestra el error de Cognito sin detalles internos', async () => {
    gw.steps = [Object.assign(new Error('interno'), { name: 'NotAuthorizedException' })];
    const f = await render();
    type(f.nativeElement, '#email', 'ana@example.com');
    type(f.nativeElement, '#password', 'mala');
    await submit(f);
    expect(f.nativeElement.querySelector('[role=alert]')?.textContent).toContain(
      'Correo o contraseña incorrectos.',
    );
  });
});

import { TestBed } from '@angular/core/testing';

import { ApiError } from '../core/api/api-error';
import { ProblemBox } from './problem-box';

describe('ProblemBox', () => {
  it('muestra mensaje, campos y el id de la solicitud', async () => {
    const f = TestBed.createComponent(ProblemBox);
    f.componentRef.setInput('problem', {
      message: 'Datos inválidos',
      fields: [{ path: 'rfc', reason: 'formato', expected: 'RFC con homoclave' }],
      correlationId: 'cid-1',
    });
    await f.whenStable();
    const el: HTMLElement = f.nativeElement;
    expect(el.querySelector('[role=alert]')?.textContent).toContain('Datos inválidos');
    expect(el.textContent?.replace(/\s+/g, ' ')).toContain(
      'rfc: formato (esperado: RFC con homoclave)',
    );
    expect(el.textContent).toContain('cid-1');
  });

  it('sin problema no muestra nada', async () => {
    const f = TestBed.createComponent(ProblemBox);
    await f.whenStable();
    expect(f.nativeElement.querySelector('[role=alert]')).toBeNull();
  });
});

describe('ApiError.from: respuestas de API Gateway', () => {
  it.each([
    [404, 'not_found', 'Error 404.'],
    [429, 'unavailable', 'Demasiadas peticiones. Espera un momento.'],
    [502, 'unavailable', 'El servicio no está disponible. Intenta de nuevo.'],
    [401, 'authentication', 'La sesión expiró. Vuelve a iniciar sesión.'],
    [400, 'internal', 'Error 400.'],
  ])('%i → %s', async (status, type, message) => {
    const e = await ApiError.from(new Response('texto, no JSON', { status }));
    expect([e.type, e.message]).toEqual([type, message]);
  });
});

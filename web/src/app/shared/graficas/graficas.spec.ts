import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { settle } from '../../../testing/fakes';
import { Contador } from '../contador';
import { cadaCuantas, etiquetaEje, etiquetaLarga, marcas, moverSeleccion } from './escala';
import { GraficaBarras } from './grafica-barras';
import { GraficaLinea, type PuntoLinea } from './grafica-linea';
import { ajustar } from './regresion';

const DIA_MS = 86_400_000;
const dia = (x: number) => new Date(Date.parse('2026-11-14T06:00:00Z') + x * DIA_MS).toISOString();

function apuntar(el: Element, tipo: string, clientX: number): void {
  el.getBoundingClientRect = () => ({ left: 0, width: 640 }) as DOMRect;
  el.dispatchEvent(new MouseEvent(tipo, { bubbles: true, clientX }));
}
function tecla(el: Element, key: string): void {
  el.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }));
}

describe('gráficas', () => {
  it('escala: marcas redondas, etiquetas en hora de México y selección', () => {
    expect(marcas(290)).toEqual([0, 100, 200, 300]);
    expect(marcas(3)).toEqual([0, 1, 2, 3]);
    expect(marcas(0)).toEqual([0, 1]);
    expect(etiquetaEje('2026-12-12T05:59:00Z', 'dia')).toContain('11');
    expect(etiquetaEje('2026-12-12T06:00:00Z', 'hora')).toBe('00:00');
    expect(etiquetaLarga('2026-12-12T06:00:00Z', 'dia')).toContain('sábado');
    expect(etiquetaLarga('2026-12-12T20:00:00Z', 'hora')).toContain('14:00');
    expect(cadaCuantas(43, 700, 'dia')).toBe(7);
    expect(cadaCuantas(24, 320, 'hora')).toBe(6);
    expect(cadaCuantas(900, 60, 'dia')).toBe(56);
    expect(moverSeleccion('ArrowRight', null, 5)).toBe(0);
    expect(moverSeleccion('ArrowRight', 4, 5)).toBe(4);
    expect(moverSeleccion('ArrowLeft', null, 5)).toBe(4);
    expect(moverSeleccion('ArrowLeft', 0, 5)).toBe(0);
    expect(moverSeleccion('End', 1, 5)).toBe(4);
    expect(moverSeleccion('Home', 3, 5)).toBe(0);
    expect(moverSeleccion('Escape', 3, 5)).toBeNull();
    expect(moverSeleccion('a', 3, 5)).toBe(3);
  });

  it('línea: traza medidos, proyección y banda; el detalle se lee con teclado y puntero', async () => {
    const puntos: PuntoLinea[] = Array.from({ length: 29 }, (_, x) => ({
      inicio: dia(x),
      valor: x === 10 ? null : 100 + x,
      completo: x < 28,
    }));
    const obs = puntos.flatMap((p, x) =>
      p.completo && p.valor !== null ? [{ x, y: p.valor }] : [],
    );
    const f = TestBed.createComponent(GraficaLinea);
    f.componentRef.setInput('titulo', 'Timbres por día');
    f.componentRef.setInput('leyenda', 'Timbres');
    f.componentRef.setInput('unidad', 'timbres');
    f.componentRef.setInput('puntos', puntos);
    f.componentRef.setInput('modelo', ajustar(obs));
    f.componentRef.setInput('proyectar', 14);
    await settle(f);
    const el: HTMLElement = f.nativeElement;
    const linea = el.querySelector('path.stroke-primary')!.getAttribute('d')!;
    expect(linea.match(/M/g)).toHaveLength(2); // el día sin dato corta la línea
    expect(el.innerHTML).not.toContain('NaN');
    expect(el.textContent).toContain('Tendencia');
    expect(el.querySelectorAll('tbody tr')).toHaveLength(42); // 28 completos + 14 proyectados

    const grupo = el.querySelector('[role=group]')!;
    const detalle = () => el.querySelector('[aria-live]')!.textContent!.replace(/\s+/g, ' ');
    tecla(grupo, 'End');
    await settle(f);
    expect(detalle()).toContain('estimados');
    expect(detalle()).toContain('Entre');
    tecla(grupo, 'Home');
    await settle(f);
    expect(detalle()).toContain('100 timbres');
    tecla(grupo, 'Escape');
    await settle(f);
    expect(detalle().trim()).toBe('');

    const util = 640 - 48 - 12;
    apuntar(grupo, 'pointermove', 48 + (util * 10) / 41);
    await settle(f);
    expect(detalle()).toContain('Sin datos');
    apuntar(grupo, 'pointermove', 48 + (util * 28) / 41);
    await settle(f);
    expect(detalle()).toContain('(en curso)');
    grupo.dispatchEvent(new Event('pointerleave'));
    await settle(f);
    expect(detalle().trim()).toBe('');
  });

  it('línea sin datos ni modelo no truena', async () => {
    const f = TestBed.createComponent(GraficaLinea);
    f.componentRef.setInput('titulo', 'x');
    f.componentRef.setInput('leyenda', 'x');
    f.componentRef.setInput('puntos', []);
    await settle(f);
    apuntar(f.nativeElement.querySelector('[role=group]'), 'pointermove', 100);
    await settle(f);
    expect(f.nativeElement.innerHTML).not.toContain('NaN');
  });

  it('barras: detalle por barra y tabla', async () => {
    const f = TestBed.createComponent(GraficaBarras);
    f.componentRef.setInput('titulo', 'Timbrados y fallos por hora');
    f.componentRef.setInput('por', 'hora');
    f.componentRef.setInput(
      'puntos',
      [
        [10, 2],
        [0, 3],
        [5, 0],
        [0, 0],
      ].map(([timbrados, fallos], i) => ({
        inicio: new Date(Date.parse('2026-12-12T12:00:00Z') + i * 3_600_000).toISOString(),
        solicitudes: timbrados + fallos,
        timbrados,
        fallos,
        latencia_p95_ms: null,
        completo: i < 3,
      })),
    );
    await settle(f);
    const el: HTMLElement = f.nativeElement;
    const grupo = el.querySelector('[role=group]')!;
    const detalle = () => el.querySelector('[aria-live]')!.textContent!.replace(/\s+/g, ' ');
    expect(el.innerHTML).not.toContain('NaN');
    expect([...el.querySelectorAll('path.fill-error')].map((p) => !!p.getAttribute('d'))).toEqual([
      true,
      true,
      false,
      false,
    ]);
    apuntar(grupo, 'pointermove', 60);
    await settle(f);
    expect(detalle()).toContain('10 timbrados');
    expect(detalle()).toContain('2 fallos');
    tecla(grupo, 'End');
    await settle(f);
    expect(detalle()).toContain('(en curso)');
    grupo.dispatchEvent(new Event('blur'));
    await settle(f);
    expect(detalle().trim()).toBe('');
    expect(el.querySelectorAll('tbody tr')).toHaveLength(4);
  });

  it('contador: anima hasta el valor exacto, o cambia de golpe con movimiento reducido', async () => {
    @Component({ imports: [Contador], template: `<app-contador [valor]="v()" />` })
    class Host {
      readonly v = signal(1200);
    }
    const f = TestBed.createComponent(Host);
    await settle(f);
    expect(f.nativeElement.textContent).toBe('1,200');

    vi.stubGlobal('matchMedia', () => ({ matches: true }));
    const cuadros: FrameRequestCallback[] = [];
    vi.stubGlobal('requestAnimationFrame', (c: FrameRequestCallback) => cuadros.push(c));
    vi.stubGlobal('cancelAnimationFrame', () => undefined);
    // Angular también agenda con requestAnimationFrame: se corren todos los pendientes
    const correr = (t: number) => cuadros.splice(0).forEach((c) => c(t));
    f.componentInstance.v.set(2000);
    await settle(f);
    correr(performance.now() + 100);
    await settle(f);
    const medio = Number(f.nativeElement.textContent.replace(',', ''));
    expect(medio).toBeGreaterThan(1200);
    expect(medio).toBeLessThan(2000);
    correr(performance.now() + 5000);
    await settle(f);
    expect(f.nativeElement.textContent).toBe('2,000');
    vi.unstubAllGlobals();
  });
});

import { Component, computed, input, resource } from '@angular/core';
import { toDataURL } from 'qrcode';

/** QR generado en el navegador: el secreto del TOTP nunca sale a un servicio externo. */
@Component({
  selector: 'app-qr',
  template: `
    @if (image.value(); as src) {
      <img [src]="src" width="200" height="200" [alt]="alt()" />
    }
  `,
})
export class QrCode {
  readonly text = input.required<string>();
  readonly alt = input('Código QR');
  private readonly request = computed(() => this.text());
  protected readonly image = resource({
    params: this.request,
    loader: ({ params }) => toDataURL(params, { width: 200, margin: 1, errorCorrectionLevel: 'M' }),
  });
}

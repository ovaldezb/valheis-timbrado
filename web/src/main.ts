import { bootstrapApplication } from '@angular/platform-browser';

import { App } from './app/app';
import { appConfig } from './app/app.config';
import { loadConfig } from './app/core/config';

loadConfig()
  .then((config) => bootstrapApplication(App, appConfig(config)))
  .catch((err: unknown) => {
    // Sin configuración válida no hay consola: se explica en la página en lugar de quedar en blanco
    const box = document.getElementById('arranque');
    if (box) {
      box.textContent = `No se pudo iniciar la consola: ${err instanceof Error ? err.message : String(err)}`;
    }
    console.error(err);
  });

import { registerLocaleData } from '@angular/common';
import localeEsMx from '@angular/common/locales/es-MX';
import {
  type ApplicationConfig,
  LOCALE_ID,
  provideBrowserGlobalErrorListeners,
} from '@angular/core';
import {
  provideRouter,
  withComponentInputBinding,
  withInMemoryScrolling,
  withViewTransitions,
} from '@angular/router';

import { routes } from './app.routes';
import { AmplifyAuthGateway } from './core/auth/amplify-auth-gateway';
import { AuthGateway } from './core/auth/auth-gateway';
import { Aws4SignedHttp, SignedHttp } from './core/api/signed-http';
import { RUNTIME_CONFIG, type RuntimeConfig } from './core/config';

/** Proveedores de la app. Las implementaciones concretas solo se eligen aquí (inversión de dependencias). */
registerLocaleData(localeEsMx);

export function appConfig(config: RuntimeConfig): ApplicationConfig {
  const auth = new AmplifyAuthGateway(config);
  return {
    providers: [
      provideBrowserGlobalErrorListeners(),
      provideRouter(
        routes,
        withComponentInputBinding(),
        withViewTransitions(),
        withInMemoryScrolling({ anchorScrolling: 'enabled', scrollPositionRestoration: 'top' }),
      ),
      { provide: LOCALE_ID, useValue: 'es-MX' },
      { provide: RUNTIME_CONFIG, useValue: config },
      { provide: AuthGateway, useValue: auth },
      { provide: SignedHttp, useValue: new Aws4SignedHttp(auth, config.region) },
    ],
  };
}

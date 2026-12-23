import { describe, expect, it } from 'vitest';
import { buildCsp } from '#/lib/security/csp';

function directives(policy: string): Record<string, string> {
  return Object.fromEntries(
    policy.split('; ').map((directive) => {
      const [name, ...rest] = directive.split(' ');
      return [name, rest.join(' ')];
    }),
  );
}

const BASE_OPTIONS = {
  apiUrl: 'https://api.dagger-ai.com',
  supabaseUrl: 'https://project.supabase.co',
};

describe('buildCsp', () => {
  it('emits all required directives with exact origins in production', () => {
    const map = directives(buildCsp({ ...BASE_OPTIONS, dev: false }));

    expect(map['default-src']).toBe("'self'");
    expect(map['base-uri']).toBe("'none'");
    expect(map['frame-ancestors']).toBe("'none'");
    expect(map['form-action']).toBe("'none'");
    expect(map['object-src']).toBe("'none'");
    expect(map['script-src']).toBe("'self'");
    expect(map['style-src']).toBe("'self' 'unsafe-inline'");
    expect(map['img-src']).toBe("'self' data:");
    expect(map['font-src']).toBe("'self' data:");
    expect(map['connect-src']).toBe(
      "'self' https://api.dagger-ai.com https://project.supabase.co",
    );
  });

  it('allows the per-request nonce on script-src in production', () => {
    const map = directives(
      buildCsp({ ...BASE_OPTIONS, dev: false, nonce: 'request-nonce-123' }),
    );

    expect(map['script-src']).toBe("'self' 'nonce-request-nonce-123'");
  });

  it('does not allow eval, unsafe-inline scripts or websockets in production', () => {
    const policy = buildCsp({ ...BASE_OPTIONS, dev: false });
    const map = directives(policy);

    expect(map['script-src']).not.toContain('unsafe-inline');
    expect(map['script-src']).not.toContain('unsafe-eval');
    expect(map['connect-src']).not.toContain('ws:');
    expect(map['connect-src']).not.toContain('wss:');
  });

  it('adds HMR allowances in development', () => {
    const map = directives(buildCsp({ ...BASE_OPTIONS, dev: true }));

    expect(map['script-src']).toContain("'unsafe-inline'");
    expect(map['script-src']).toContain("'unsafe-eval'");
    expect(map['connect-src']).toContain('ws:');
    expect(map['connect-src']).toContain('wss:');
  });

  it('never includes require-trusted-types-for', () => {
    expect(buildCsp({ ...BASE_OPTIONS, dev: false })).not.toContain(
      'require-trusted-types-for',
    );
    expect(buildCsp({ ...BASE_OPTIONS, dev: true })).not.toContain(
      'require-trusted-types-for',
    );
  });

  it('reduces URLs with paths to their origin', () => {
    const map = directives(
      buildCsp({
        apiUrl: 'https://api.example.com/v1/path',
        supabaseUrl: 'https://example.supabase.co/auth/v1',
        dev: false,
      }),
    );

    expect(map['connect-src']).toBe(
      "'self' https://api.example.com https://example.supabase.co",
    );
  });
});

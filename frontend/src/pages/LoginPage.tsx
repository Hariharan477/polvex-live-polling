import { useState } from 'react';
import type { SubmitEvent } from 'react';
import { GoogleSignInButton } from '@/components/auth/GoogleSignInButton';
import { Button, FormField } from '@/components/ui';
import { useAuth } from '@/hooks/useAuth';
import { ApiError } from '@/services/apiClient';
import './AuthPages.css';

export interface LoginPageProps {
  readonly onSwitchToSignup: () => void;
  readonly onAuthenticated: () => void;
}

interface LoginFieldErrors {
  readonly email?: string;
  readonly password?: string;
}

const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

function validateLogin(email: string, password: string): LoginFieldErrors {
  const errors: { email?: string; password?: string } = {};
  const trimmedEmail = email.trim();

  if (!trimmedEmail) {
    errors.email = 'Email address is required';
  } else if (!EMAIL_PATTERN.test(trimmedEmail)) {
    errors.email = 'Enter a valid email address';
  }

  if (!password) {
    errors.password = 'Password is required';
  }

  return errors;
}

export function LoginPage({
  onSwitchToSignup,
  onAuthenticated,
}: LoginPageProps) {
  const { login } = useAuth();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [fieldErrors, setFieldErrors] = useState<LoginFieldErrors>({});
  const [serverError, setServerError] = useState<string | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);

  async function handleSubmit(event: SubmitEvent<HTMLFormElement>): Promise<void> {
    event.preventDefault();
    setServerError(null);

    const validation = validateLogin(email, password);
    setFieldErrors(validation);
    if (validation.email || validation.password) {
      return;
    }

    setIsSubmitting(true);
    try {
      await login({
        email: email.trim(),
        password,
      });
      onAuthenticated();
    } catch (err: unknown) {
      if (err instanceof ApiError) {
        if (err.code === 'csrf_invalid') {
          setServerError(
            'Security verification expired. Please try again with cookies enabled.',
          );
        } else {
          setServerError(err.message);
        }
      } else {
        setServerError('Unable to sign in right now. Please try again.');
      }
    } finally {
      setIsSubmitting(false);
    }
  }

  return (
    <main className="polvex-auth-layout">
      <div className="polvex-auth-wrapper">
        <section className="polvex-auth-showcase" aria-label="POLVEX overview">
          <div>
            <div className="polvex-auth-brand polvex-auth-brand--full">
              <img
                src="/assets/branding/polvex-logo.png"
                alt="POLVEX"
                className="polvex-auth-brand__full-logo"
              />
            </div>

            <h1
              className="polvex-auth-showcase__title"
              style={{ marginTop: 'var(--space-6)' }}
            >
              Your voice matters.
            </h1>

            <p className="polvex-auth-showcase__copy">
              Create polls. Share opinions. Discover results in a clean,
              focused workspace built for live audiences.
            </p>
          </div>

          <div className="polvex-auth-preview-widget" aria-hidden="true">
            <div className="polvex-auth-preview-widget__label">
              Poll results
            </div>
            <div className="polvex-auth-preview-bars">
              <div className="polvex-auth-preview-bar">
                <div
                  className="polvex-auth-preview-bar__fill"
                  style={{ width: '82%' }}
                />
              </div>
              <div className="polvex-auth-preview-bar">
                <div
                  className="polvex-auth-preview-bar__fill"
                  style={{ width: '54%', opacity: 0.72 }}
                />
              </div>
              <div className="polvex-auth-preview-bar">
                <div
                  className="polvex-auth-preview-bar__fill"
                  style={{ width: '36%', opacity: 0.48 }}
                />
              </div>
            </div>
            <div className="polvex-auth-preview-widget__caption">
              Real-time voting statistics
            </div>
          </div>

          <ul className="polvex-auth-highlights">
            <li className="polvex-auth-highlights__item">
              <span className="polvex-auth-highlights__bullet" aria-hidden="true">
                1
              </span>
              <span>Create polls in seconds.</span>
            </li>
            <li className="polvex-auth-highlights__item">
              <span className="polvex-auth-highlights__bullet" aria-hidden="true">
                2
              </span>
              <span>Share polls with anyone.</span>
            </li>
            <li className="polvex-auth-highlights__item">
              <span className="polvex-auth-highlights__bullet" aria-hidden="true">
                3
              </span>
              <span>Watch votes update live.</span>
            </li>
          </ul>
        </section>

        <section
          className="polvex-auth-card"
          aria-labelledby="polvex-login-heading"
        >
          <div className="polvex-auth-card__mobile-brand">
            <img
              src="/assets/branding/polvex-icon.png"
              alt=""
              className="polvex-auth-brand__logo"
              aria-hidden="true"
            />
            <span className="polvex-auth-brand__name">POLVEX</span>
          </div>

          <header className="polvex-auth-card__header">
            <h2 id="polvex-login-heading" className="polvex-auth-card__title">
              Welcome back
            </h2>
            <p className="polvex-auth-card__subtitle">
              Sign in with your POLVEX account credentials
            </p>
          </header>

          <form
            className="polvex-auth-form"
            noValidate
            onSubmit={(e) => {
              void handleSubmit(e);
            }}
          >
            {serverError && (
              <div className="polvex-auth-alert" role="alert">
                {serverError}
              </div>
            )}

            <FormField
              label="Email address"
              type="email"
              name="email"
              autoComplete="email"
              placeholder="you@organization.com"
              value={email}
              error={fieldErrors.email}
              disabled={isSubmitting}
              onChange={(e) => {
                setEmail(e.target.value);
                if (serverError) {
                  setServerError(null);
                }
                if (fieldErrors.email) {
                  setFieldErrors((prev) => ({ ...prev, email: undefined }));
                }
              }}
            />

            <FormField
              label="Password"
              type="password"
              name="password"
              autoComplete="current-password"
              placeholder="Enter your password"
              value={password}
              error={fieldErrors.password}
              disabled={isSubmitting}
              allowPasswordToggle
              onChange={(e) => {
                setPassword(e.target.value);
                if (serverError) {
                  setServerError(null);
                }
                if (fieldErrors.password) {
                  setFieldErrors((prev) => ({ ...prev, password: undefined }));
                }
              }}
            />

            <Button
              type="submit"
              variant="primary"
              size="lg"
              className="polvex-auth-submit"
              disabled={isSubmitting}
            >
              {isSubmitting ? 'Signing in...' : 'Sign in'}
            </Button>
          </form>

          <div className="polvex-auth-divider" aria-hidden="true">
            <span>or</span>
          </div>

          <GoogleSignInButton
            disabled={isSubmitting}
            onStart={() => {
              setServerError(null);
            }}
            onSuccess={onAuthenticated}
            onError={(message) => {
              setServerError(message);
            }}
          />

          <footer className="polvex-auth-card__footer">
            New to POLVEX?{' '}
            <button
              type="button"
              className="polvex-auth-link"
              onClick={onSwitchToSignup}
            >
              Create an account
            </button>
          </footer>
        </section>
      </div>
    </main>
  );
}

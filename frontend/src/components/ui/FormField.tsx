import { useId, useState } from 'react';
import type { InputHTMLAttributes } from 'react';
import './FormField.css';

export interface FormFieldProps
  extends Omit<InputHTMLAttributes<HTMLInputElement>, 'id'> {
  readonly label: string;
  readonly id?: string;
  readonly hint?: string;
  readonly error?: string;
  readonly allowPasswordToggle?: boolean;
}

export function FormField({
  label,
  id,
  hint,
  error,
  type = 'text',
  allowPasswordToggle = false,
  className = '',
  ...rest
}: FormFieldProps) {
  const generatedId = useId();
  const inputId = id ?? generatedId;
  const errorId = `${inputId}-error`;
  const [isPasswordVisible, setIsPasswordVisible] = useState(false);

  const isPasswordField = type === 'password' && allowPasswordToggle;
  const effectiveType = isPasswordField
    ? isPasswordVisible
      ? 'text'
      : 'password'
    : type;

  const inputClasses = [
    'polvex-field__input',
    isPasswordField ? 'polvex-field__input--with-toggle' : '',
    error ? 'polvex-field__input--error' : '',
    className,
  ]
    .filter(Boolean)
    .join(' ');

  return (
    <div className="polvex-field">
      <div className="polvex-field__label-row">
        <label htmlFor={inputId} className="polvex-field__label">
          {label}
        </label>
        {hint && <span className="polvex-field__hint">{hint}</span>}
      </div>

      <div className="polvex-field__control">
        <input
          id={inputId}
          type={effectiveType}
          className={inputClasses}
          aria-invalid={error ? 'true' : 'false'}
          aria-describedby={error ? errorId : undefined}
          {...rest}
        />

        {isPasswordField && (
          <button
            type="button"
            className="polvex-field__toggle"
            aria-label={isPasswordVisible ? 'Hide password' : 'Show password'}
            aria-pressed={isPasswordVisible}
            onClick={() => {
              setIsPasswordVisible((prev) => !prev);
            }}
          >
            {isPasswordVisible ? 'Hide' : 'Show'}
          </button>
        )}
      </div>

      {error && (
        <p id={errorId} className="polvex-field__error" role="alert">
          {error}
        </p>
      )}
    </div>
  );
}

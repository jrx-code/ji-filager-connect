// The sentence a refused change shows, in the reader's language where the
// extension has one. The built-in stock names its refusal by a key and a bad
// field by its name; Filager sends its own Polish sentence, shown as it is.
type Translate = (
  key: string,
  params?: Record<string, string | number>,
) => string;

const KEYS = new Set([
  'changed',
  'empty',
  'gone',
  'loaded',
  'duplicate',
  'inUse',
]);
const FIELDS = new Set([
  'name',
  'vendor',
  'material',
  'color',
  'diameter',
  'density',
  'weight',
  'spool_weight',
  'initial',
  'remaining',
  'location',
  'filament_id',
]);

const paramsOf = (error: unknown): Record<string, unknown> => {
  if (typeof error !== 'object' || error === null || !('params' in error))
    return {};
  const params = error.params;

  return typeof params === 'object' && params !== null
    ? (params as Record<string, unknown>)
    : {};
};

export const reasonOf = (error: unknown, t: Translate): string | undefined => {
  const { key, field } = paramsOf(error);
  if (typeof key === 'string' && KEYS.has(key))
    return t(`ji-filager.reason.${key}`);
  if (typeof field === 'string' && FIELDS.has(field))
    return t('ji-filager.reason.field', {
      field: t(`ji-filager.field.${field}`),
    });

  // An ApiError reads `<code>: <reason>`. The reason is the backend's own sentence.
  return error instanceof Error
    ? error.message.replace(/^\S+\/[A-Z_]+: /, '')
    : undefined;
};

/** A typed number with a comma or a dot, or undefined for an empty field. NaN is not a number. */
export const typedNumber = (value: string): number | undefined => {
  const trimmed = value.trim().replace(',', '.');
  if (trimmed === '') return undefined;

  return /^\d+(\.\d+)?$/.test(trimmed) ? Number(trimmed) : Number.NaN;
};

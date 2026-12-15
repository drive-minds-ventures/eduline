import { describe, expect, it } from 'vitest';
import { ApiError } from '../web/api';
import { TRAINING_DICTS, trainingErrorText } from '../web/trainingText';

describe('trainingErrorText', () => {
  it('words known server codes in the staff language', () => {
    const e = new ApiError(409, 'class_full', 'no seats left in this class');
    expect(trainingErrorText(TRAINING_DICTS.mn, e)).toBe(TRAINING_DICTS.mn.errors.class_full);
    expect(trainingErrorText(TRAINING_DICTS.ko, e)).toBe(TRAINING_DICTS.ko.errors.class_full);
  });

  it('treats any 403 as no permission and keeps the server message for unknown codes', () => {
    expect(trainingErrorText(TRAINING_DICTS.en, new ApiError(403, 'something_new', 'nope'))).toBe(TRAINING_DICTS.en.errors.forbidden);
    expect(trainingErrorText(TRAINING_DICTS.en, new ApiError(400, 'bad_request', 'seats must be at least 1'))).toBe('seats must be at least 1');
    expect(trainingErrorText(TRAINING_DICTS.en, new Error('network down'))).toBe('network down');
  });

  it('has the same error codes in every language', () => {
    const codes = Object.keys(TRAINING_DICTS.mn.errors).sort();
    expect(Object.keys(TRAINING_DICTS.en.errors).sort()).toEqual(codes);
    expect(Object.keys(TRAINING_DICTS.ko.errors).sort()).toEqual(codes);
  });
});

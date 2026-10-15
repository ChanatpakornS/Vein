import { ApiError } from './client';
import { dateAt } from '@/lib/i18n/format';
import type { PersonalData } from './types';

// base64Of is file's bytes in base64, as the import takes them. It encodes
// in chunks, so a large file does not overflow the call stack. A file
// changed, moved or deleted since it was picked can no longer be read: that
// is a file_unreadable error, which asks for the file again.
export async function base64Of(file: Blob): Promise<string> {
  let buffer: ArrayBuffer;
  try {
    buffer = await file.arrayBuffer();
  } catch {
    throw new ApiError(0, 'file_unreadable');
  }
  const bytes = new Uint8Array(buffer);
  let binary = '';
  for (let i = 0; i < bytes.length; i += 0x8000) {
    binary += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  }
  return btoa(binary);
}

// exportZone is the time zone a data file is named in, the hospital's, so
// an export just after midnight there is named for that day.
export const exportZone = 'Asia/Bangkok';

// dataFileName is the name a person's data is saved as: their staff ID and
// the day it was exported in Bangkok, such as
// vein-data-N0001-2026-11-12.json.
export function dataFileName(data: PersonalData): string {
  const id = data.person.staffId.replace(/[^\p{L}\p{N}_-]/gu, '-');
  return `vein-data-${id}-${dateAt(data.exportedAt, exportZone)}.json`;
}

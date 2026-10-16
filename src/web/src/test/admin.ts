import type { ShiftType, Track, Unit } from '@/lib/api/types';

// A small organisation for the setup screens' tests: the hospital, its
// medicine department and a ward under it, one nursing track and a
// morning shift.
export const root: Unit = {
  id: '00000000-0000-4000-8000-000000000001',
  name: 'Wattana',
  boundary: true,
};
export const medicine: Unit = {
  id: '00000000-0000-4000-8000-000000000002',
  parentId: root.id,
  name: 'Medicine',
  boundary: true,
};
export const ward: Unit = {
  id: '00000000-0000-4000-8000-000000000003',
  parentId: medicine.id,
  name: 'Ward 5',
  boundary: false,
};
export const units = [root, medicine, ward];

export const nursing: Track = {
  id: '00000000-0000-4000-8000-000000000010',
  name: 'Nursing',
  ranks: [
    { id: '00000000-0000-4000-8000-000000000011', name: 'PN', level: 1 },
    { id: '00000000-0000-4000-8000-000000000012', name: 'RN', level: 2 },
  ],
};

export const morning: ShiftType = {
  id: '00000000-0000-4000-8000-000000000020',
  code: 'ช',
  label: 'Morning',
  start: '08:00',
  lengthMinutes: 480,
  colour: '#ffd700',
  trackId: nursing.id,
};

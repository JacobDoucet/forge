import { createAuditRecord, deleteAuditRecord, searchAuditRecords, selectAuditRecordById, updateAuditRecord } from './generated/api/audit-record-endpoints';
import { searchDirectoryRecords, selectDirectoryRecordById } from './generated/api/directory-record-endpoints';
import { createProfileRecord, deleteProfileRecord, searchProfileRecords, selectProfileRecordByByCode, selectProfileRecordById, updateProfileRecord } from './generated/api/profile-record-endpoints';
import { createWorkRecord, deleteWorkRecord, searchWorkRecords, selectWorkRecordById, updateWorkRecord } from './generated/api/work-record-endpoints';

type Equal<A, B> = [A] extends [B] ? [B] extends [A] ? true : false : false;
type Expect<T extends true> = T;

type WorkSearch = Parameters<typeof searchWorkRecords>[0];
type DirectorySearch = Parameters<typeof searchDirectoryRecords>[0];
type WorkLookup = Parameters<typeof selectWorkRecordById>[0];
type WorkCreate = Parameters<typeof createWorkRecord>[0];
type WorkUpdate = Parameters<typeof updateWorkRecord>[0];
type WorkDelete = Parameters<typeof deleteWorkRecord>[0];
type DirectoryLookup = Parameters<typeof selectDirectoryRecordById>[0];
type WorkRow = NonNullable<Awaited<ReturnType<typeof searchWorkRecords>>['data']>[number]['workRecord'];
type DirectoryRow = NonNullable<Awaited<ReturnType<typeof searchDirectoryRecords>>['data']>[number]['directoryRecord'];
type WorkLookupRow = Awaited<ReturnType<typeof selectWorkRecordById>>['workRecord'];
type DirectoryLookupRow = Awaited<ReturnType<typeof selectDirectoryRecordById>>['directoryRecord'];
type AuditSearch = Parameters<typeof searchAuditRecords>[0];
type AuditCreate = Parameters<typeof createAuditRecord>[0];
type AuditUpdate = Parameters<typeof updateAuditRecord>[0];
type AuditDelete = Parameters<typeof deleteAuditRecord>[0];
type AuditLookupRow = Awaited<ReturnType<typeof selectAuditRecordById>>['auditRecord'];
type ProfileSearch = Parameters<typeof searchProfileRecords>[0];
type ProfileCreate = Parameters<typeof createProfileRecord>[0];
type ProfileUpdate = Parameters<typeof updateProfileRecord>[0];
type ProfileDelete = Parameters<typeof deleteProfileRecord>[0];
type ProfileLookupRow = Awaited<ReturnType<typeof selectProfileRecordById>>['profileRecord'];
type ProfileUniqueRow = Awaited<ReturnType<typeof selectProfileRecordByByCode>>['profileRecord'];

export type MixedReadContract = [
    Expect<Equal<WorkSearch, DirectorySearch>>,
    Expect<Equal<WorkLookup, DirectoryLookup>>,
    Expect<Equal<WorkRow, DirectoryRow>>,
    Expect<Equal<WorkLookupRow, DirectoryLookupRow>>,
    Expect<Equal<NonNullable<NonNullable<AuditLookupRow>['tags']>, string[]>>,
    Expect<Equal<NonNullable<NonNullable<ProfileLookupRow>['labels']>, Record<string, string>>>,
    Expect<Equal<ProfileUniqueRow, ProfileLookupRow>>,
];

export const mixedSearch = {
    baseUrl: 'https://forge-fixture.invalid',
    query: { labelIn: ['alpha-a', 'alpha-b', 'foreign'] },
    sort: { label: -1 },
    projection: { id: true, label: true, secret: true },
    limit: 1,
    skip: 1,
} satisfies WorkSearch & DirectorySearch;

export const arraySearch = {
    baseUrl: 'https://forge-fixture.invalid',
    query: { tagsEq: 'kept', tagsEmpty: false },
    projection: { id: true, tags: true, samples: true },
    limit: 1,
} satisfies AuditSearch;

export const arrayCreate = {
    baseUrl: 'https://forge-fixture.invalid',
    data: { label: 'typed array create', tenantId: 'alpha', tags: ['one', '', 'one'] },
} satisfies AuditCreate;

export const arrayUpdate = {
    baseUrl: 'https://forge-fixture.invalid',
    data: { id: '000000000000000000000001', tags: [] },
} satisfies AuditUpdate;

export const mapSearch = {
    baseUrl: 'https://forge-fixture.invalid',
    query: { labelEq: 'matched' },
    projection: { id: true, labels: true, counts: true },
    limit: 1,
} satisfies ProfileSearch;

export const mapCreate = {
    baseUrl: 'https://forge-fixture.invalid',
    data: { label: 'typed map create', tenantId: 'alpha', labels: { 'literal.key': '', '$literal': 'kept' } },
} satisfies ProfileCreate;

export const mapUpdate = {
    baseUrl: 'https://forge-fixture.invalid',
    data: { id: '000000000000000000000001', labels: {} },
} satisfies ProfileUpdate;

export const scalarCreate = {
    baseUrl: 'https://forge-fixture.invalid',
    data: { label: 'typed create', tenantId: 'alpha', secret: 'hidden' },
} satisfies WorkCreate;

export const scalarUpdate = {
    baseUrl: 'https://forge-fixture.invalid',
    data: { id: '000000000000000000000001', label: 'typed update' },
} satisfies WorkUpdate;

export const scalarDelete = {
    baseUrl: 'https://forge-fixture.invalid',
    id: '000000000000000000000001',
} satisfies WorkDelete;

export const collectionDelete = {
    baseUrl: 'https://forge-fixture.invalid',
    id: '000000000000000000000004',
} satisfies AuditDelete & ProfileDelete;

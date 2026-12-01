// This file is auto-generated. DO NOT EDIT.

import { UserSearchQuery, UserWithRefs, UserWithRefsProjection } from '../model/user-api';
import { SelectManyResponse, MutationResponse, AggregateResponse } from './model';
import { ApiError } from './errors';
import { User, UserSortParams } from '../model/user-model';
import { Account, AccountProjection } from '../model/account-model';
import { Group, GroupProjection } from '../model/group-model';

export type SearchUsersParams = {
    baseUrl: string;
    query: UserSearchQuery;
    sort?: UserSortParams;
    projection?: UserWithRefsProjection;
    limit?: number;
    skip?: number;
}

async function newApiError(response: Response, defaultText: string): Promise<ApiError> {
    let text = defaultText;
    try {
        text = await response.text();
    } catch(_) {}
    return new ApiError(text);
}

export function searchUsers(params: SearchUsersParams): Promise<SelectManyResponse<UserWithRefs>> {
    return fetch(`${params.baseUrl}/users/search`, {
        method: 'POST',
        headers: {
            'Content-Type': 'application/json',
        },
        body: JSON.stringify({
            query: params.query,
            sort: params.sort,
            projection: params.projection,
            limit: params.limit,
            skip: params.skip,
        }),
    }).then(async (response) => {
        if (!response.ok) {
            const err = await newApiError(response, 'Failed to search User');
            return Promise.reject(err);
        }
        return response.json();
    });
}

export type SelectUserByIdParams = {
    baseUrl: string;
    id: string;
    projection?: UserWithRefsProjection;
}

export function selectUserById(params: SelectUserByIdParams): Promise<UserWithRefs> {
    return fetch(`${params.baseUrl}/users/id/${params.id}`, {
          method: 'POST',
          headers: {
              'Content-Type': 'application/json',
          },
          body: JSON.stringify({
              projection: params.projection,
          }),
    }).then(async (response) => {
          if (!response.ok) {
              const err = await newApiError(response, 'Failed to select User');
              return Promise.reject(err);
          }
          return response.json();
     });
}

export type SelectUserByEmailIdxParams = {
    baseUrl: string;
    email: string;
    projection?: UserWithRefsProjection;
}

export function selectUserByEmailIdx(params: SelectUserByEmailIdxParams): Promise<UserWithRefs> {
    return fetch(`${params.baseUrl}/users/email/${params.email}`, {
          method: 'POST',
          headers: {
              'Content-Type': 'application/json',
          },
          body: JSON.stringify({
              projection: params.projection,
          }),
    }).then(async (response) => {
          if (!response.ok) {
              const err = await newApiError(response, 'Failed to select User');
              return Promise.reject(err);
          }
          return response.json();
     });
}

export type SaveUserParams = {
    baseUrl: string;
    data: User;
}

export function createUser(params: SaveUserParams): Promise<MutationResponse<User>> {
    return fetch(`${params.baseUrl}/users/create`, {
        method: 'POST',
        headers: {
            'Content-Type': 'application/json',
        },
        body: JSON.stringify({ data: params.data }),
    }).then(async (response) => {
        if (!response.ok) {
            const err = await newApiError(response, 'Failed to create User');
            return Promise.reject(err);
        }
        return response.json();
    });
}

export function updateUser(params: SaveUserParams): Promise<MutationResponse<User>> {
    return fetch(`${params.baseUrl}/users/update`, {
        method: 'PATCH',
        headers: {
            'Content-Type': 'application/json',
        },
        body: JSON.stringify({ data: params.data }),
    }).then(async (response) => {
        if (!response.ok) {
            const err = await newApiError(response, 'Failed to update User');
            return Promise.reject(err);
        }
        return response.json();
    });
}

export type DeleteUserParams = {
    baseUrl: string;
    id: string;
}

export function deleteUser({ baseUrl, id }: DeleteUserParams): Promise<void> {
    return fetch(`${baseUrl}/users/delete/${id}`, {
        method: 'DELETE',
    }).then(async (response) => {
        if (!response.ok) {
            const err = await newApiError(response, 'Failed to delete User');
            return Promise.reject(err);
        }
        return;
    });
}

// Aggregation types
export type AggregateMethod = 'sum' | 'avg' | 'min' | 'max' | 'count' | 'first' | 'last';

// Type-safe aggregatable fields
export const UserAggregateFields = {
    AuthorityRevision: 'authorityRevision',
} as const;

export type UserAggregateField = typeof UserAggregateFields[keyof typeof UserAggregateFields];

// Type-safe group-by fields
export const UserGroupByFields = {
    AccountId: 'accountId',
    AuthorityRevision: 'authorityRevision',
    Email: 'email',
    FirstName: 'firstName',
    GroupId: 'groupId',
    Language: 'language',
    LastName: 'lastName',
    TenantId: 'tenantId',
} as const;

export type UserGroupByField = typeof UserGroupByFields[keyof typeof UserGroupByFields];

export type AggregateFieldSpec = {
    field: UserAggregateField;
    method: AggregateMethod;
    alias?: string;
}

// Aggregate result row with partial model fields and metadata
export type UserAggregateResultRow = {
    // Group-by fields (original types)
    accountId?: string | null;
    authorityRevision?: number | null;
    email?: string | null;
    firstName?: string | null;
    groupId?: string | null;
    language?: string | null;
    lastName?: string | null;
    tenantId?: string | null;
    // Aggregate fields - always numbers since they're results of sum/avg/etc
    // Ref field account
    account?: Account | null;
    // Ref field group
    group?: Group | null;
    // Metadata indicating which fields are populated
    __groupKeys: UserGroupByField[];
    __aggregateKeys: string[];
}

export type UserAggregateResponse = {
    data: UserAggregateResultRow[];
    total: number;
}

export type AggregateUserParams = {
    baseUrl: string;
    query: UserSearchQuery;
    fields: AggregateFieldSpec[];
    groupBy: UserGroupByField[];
    accountProjection?: AccountProjection;
    groupProjection?: GroupProjection;
}

export function aggregateUsers(params: AggregateUserParams): Promise<UserAggregateResponse> {
    return fetch(`${params.baseUrl}/users/aggregate`, {
        method: 'POST',
        headers: {
            'Content-Type': 'application/json',
        },
        body: JSON.stringify({
            query: params.query,
            fields: params.fields,
            groupBy: params.groupBy,
            accountProjection: params.accountProjection,
            groupProjection: params.groupProjection,
        }),
    }).then(async (response) => {
        if (!response.ok) {
            const err = await newApiError(response, 'Failed to aggregate User');
            return Promise.reject(err);
        }
        return response.json();
    });
}

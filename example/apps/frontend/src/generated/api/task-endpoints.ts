// This file is auto-generated. DO NOT EDIT.

import { TaskSearchQuery, TaskWithRefs, TaskWithRefsProjection } from '../model/task-api';
import { SelectManyResponse, MutationResponse, AggregateResponse } from './model';
import { ApiError } from './errors';
import { Task, TaskSortParams } from '../model/task-model';
import { TaskStatus } from '../model/task-status-enum';

export type SearchTasksParams = {
    baseUrl: string;
    query: TaskSearchQuery;
    sort?: TaskSortParams;
    projection?: TaskWithRefsProjection;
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

export function searchTasks(params: SearchTasksParams): Promise<SelectManyResponse<TaskWithRefs>> {
    return fetch(`${params.baseUrl}/tasks/search`, {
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
            const err = await newApiError(response, 'Failed to search Task');
            return Promise.reject(err);
        }
        return response.json();
    });
}

export type SelectTaskByIdParams = {
    baseUrl: string;
    id: string;
    projection?: TaskWithRefsProjection;
}

export function selectTaskById(params: SelectTaskByIdParams): Promise<TaskWithRefs> {
    return fetch(`${params.baseUrl}/tasks/id/${params.id}`, {
          method: 'POST',
          headers: {
              'Content-Type': 'application/json',
          },
          body: JSON.stringify({
              projection: params.projection,
          }),
    }).then(async (response) => {
          if (!response.ok) {
              const err = await newApiError(response, 'Failed to select Task');
              return Promise.reject(err);
          }
          return response.json();
     });
}

export type SaveTaskParams = {
    baseUrl: string;
    data: Task;
}

export function createTask(params: SaveTaskParams): Promise<MutationResponse<Task>> {
    return fetch(`${params.baseUrl}/tasks/create`, {
        method: 'POST',
        headers: {
            'Content-Type': 'application/json',
        },
        body: JSON.stringify({ data: params.data }),
    }).then(async (response) => {
        if (!response.ok) {
            const err = await newApiError(response, 'Failed to create Task');
            return Promise.reject(err);
        }
        return response.json();
    });
}

export function updateTask(params: SaveTaskParams): Promise<MutationResponse<Task>> {
    return fetch(`${params.baseUrl}/tasks/update`, {
        method: 'PATCH',
        headers: {
            'Content-Type': 'application/json',
        },
        body: JSON.stringify({ data: params.data }),
    }).then(async (response) => {
        if (!response.ok) {
            const err = await newApiError(response, 'Failed to update Task');
            return Promise.reject(err);
        }
        return response.json();
    });
}

export type DeleteTaskParams = {
    baseUrl: string;
    id: string;
}

export function deleteTask({ baseUrl, id }: DeleteTaskParams): Promise<void> {
    return fetch(`${baseUrl}/tasks/delete/${id}`, {
        method: 'DELETE',
    }).then(async (response) => {
        if (!response.ok) {
            const err = await newApiError(response, 'Failed to delete Task');
            return Promise.reject(err);
        }
        return;
    });
}

// Aggregation types
export type AggregateMethod = 'sum' | 'avg' | 'min' | 'max' | 'count' | 'first' | 'last';

// Type-safe aggregatable fields
export const TaskAggregateFields = {
    Counter32: 'counter32',
    Counter64: 'counter64',
} as const;

export type TaskAggregateField = typeof TaskAggregateFields[keyof typeof TaskAggregateFields];

// Type-safe group-by fields
export const TaskGroupByFields = {
    AssigneeId: 'assigneeId',
    Counter32: 'counter32',
    Counter64: 'counter64',
    Description: 'description',
    DueDate: 'dueDate',
    RestrictedNote: 'restrictedNote',
    Title: 'title',
} as const;

export type TaskGroupByField = typeof TaskGroupByFields[keyof typeof TaskGroupByFields];

export type AggregateFieldSpec = {
    field: TaskAggregateField;
    method: AggregateMethod;
    alias?: string;
}

// Aggregate result row with partial model fields and metadata
export type TaskAggregateResultRow = {
    // Group-by fields (original types)
    assigneeId?: string | null;
    counter32?: number | null;
    counter64?: number | null;
    description?: string | null;
    dueDate?: string | null;
    restrictedNote?: string | null;
    title?: string | null;
    // Aggregate fields - always numbers since they're results of sum/avg/etc
    // Metadata indicating which fields are populated
    __groupKeys: TaskGroupByField[];
    __aggregateKeys: string[];
}

export type TaskAggregateResponse = {
    data: TaskAggregateResultRow[];
    total: number;
}

export type AggregateTaskParams = {
    baseUrl: string;
    query: TaskSearchQuery;
    fields: AggregateFieldSpec[];
    groupBy: TaskGroupByField[];
}

export function aggregateTasks(params: AggregateTaskParams): Promise<TaskAggregateResponse> {
    return fetch(`${params.baseUrl}/tasks/aggregate`, {
        method: 'POST',
        headers: {
            'Content-Type': 'application/json',
        },
        body: JSON.stringify({
            query: params.query,
            fields: params.fields,
            groupBy: params.groupBy,
        }),
    }).then(async (response) => {
        if (!response.ok) {
            const err = await newApiError(response, 'Failed to aggregate Task');
            return Promise.reject(err);
        }
        return response.json();
    });
}

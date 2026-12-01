// This file is auto-generated. DO NOT EDIT.

import { ActorTrace, ActorTraceProjection } from './actor-trace-model';

export type Account = {
  id?: string;
  created?: ActorTrace;
  name?: string;
  updated?: ActorTrace;
  updatedByUser?: ActorTrace;
}

export type AccountProjection = {
    id?: boolean;
    created?: boolean;
		createdFields?: ActorTraceProjection;
    name?: boolean;
    updated?: boolean;
		updatedFields?: ActorTraceProjection;
    updatedByUser?: boolean;
		updatedByUserFields?: ActorTraceProjection;
}

export type AccountSortParams = {
    createdAt?: -1 | 1;
    updatedAt?: -1 | 1;
}

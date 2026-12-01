// This file is auto-generated. DO NOT EDIT.

import { ActorTrace, ActorTraceProjection } from './actor-trace-model';

export type TenantRecord = {
  id?: string;
  created?: ActorTrace;
  name?: string;
  tenantId?: string;
  updated?: ActorTrace;
  updatedByUser?: ActorTrace;
}

export type TenantRecordProjection = {
    id?: boolean;
    created?: boolean;
		createdFields?: ActorTraceProjection;
    name?: boolean;
    tenantId?: boolean;
    updated?: boolean;
		updatedFields?: ActorTraceProjection;
    updatedByUser?: boolean;
		updatedByUserFields?: ActorTraceProjection;
}

export type TenantRecordSortParams = {
    createdAt?: -1 | 1;
    updatedAt?: -1 | 1;
}

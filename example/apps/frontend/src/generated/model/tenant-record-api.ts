// This file is auto-generated. DO NOT EDIT.

import { ActorTraceSearchQuery } from './actor-trace-api';

export type SelectTenantRecordByIdQuery = {
    id: string;
}

export type TenantRecordSearchQuery = {
    // id (Ref<TenantRecord>) search options
    idEq?: string;
    idIn?: string[];
    idNin?: string[];
    idExists?: boolean;
    // created (ActorTrace) search options
    created?: ActorTraceSearchQuery;
    // name (string) search options
    nameEq?: string;
    nameNe?: string;
    nameGt?: string;
    nameGte?: string;
    nameLt?: string;
    nameLte?: string;
    nameIn?: string[];
    nameNin?: string[];
    nameExists?: boolean;
    nameLike?: string;
    nameNlike?: string;
    // tenantId (string) search options
    tenantIdEq?: string;
    tenantIdNe?: string;
    tenantIdGt?: string;
    tenantIdGte?: string;
    tenantIdLt?: string;
    tenantIdLte?: string;
    tenantIdIn?: string[];
    tenantIdNin?: string[];
    tenantIdExists?: boolean;
    tenantIdLike?: string;
    tenantIdNlike?: string;
    // updated (ActorTrace) search options
    updated?: ActorTraceSearchQuery;
    // updatedByUser (ActorTrace) search options
    updatedByUser?: ActorTraceSearchQuery;
}

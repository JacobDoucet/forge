// This file is auto-generated. DO NOT EDIT.

import { User, UserProjection } from './user-model';
import { ActorTraceSearchQuery } from './actor-trace-api';

export type SelectAccountByIdQuery = {
    id: string;
}

export type AccountSearchQuery = {
    // id (Ref<Account>) search options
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
    // updated (ActorTrace) search options
    updated?: ActorTraceSearchQuery;
    // updatedByUser (ActorTrace) search options
    updatedByUser?: ActorTraceSearchQuery;
}

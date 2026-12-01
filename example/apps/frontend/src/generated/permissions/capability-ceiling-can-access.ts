// This file is auto-generated. DO NOT EDIT.

import { CapabilityCeiling } from '../model/capability-ceiling-model';
import { ActorRole } from '../model/actor-role-model';
import { ActorCanAccessFunc } from './actor';

type canAccessCapabilityCeiling<T = CapabilityCeiling> = ActorCanAccessFunc<T> & {
    field: {
        label: ActorCanAccessFunc<CapabilityCeiling>;
        maxLevel: ActorCanAccessFunc<CapabilityCeiling>;
        regions: ActorCanAccessFunc<CapabilityCeiling>;
    }
};

export const canReadCapabilityCeiling = NewCanReadCapabilityCeiling(
    (actorRoles: ActorRole[], obj?: CapabilityCeiling) => {
        return true;
    },
);

export const canWriteCapabilityCeiling = NewCanWriteCapabilityCeiling(
    (actorRoles: ActorRole[], obj?: CapabilityCeiling) => {
          return true;
    },
);

export function NewCanReadCapabilityCeiling<T = CapabilityCeiling>(canAccessObj: ActorCanAccessFunc<T>): canAccessCapabilityCeiling<T> {
    return Object.assign(
        function (actorRoles: ActorRole[], obj?: T) {
            return canAccessObj(actorRoles, obj);
        },
        {
            field: {
                label: (_actorRoles: ActorRole[], _obj?: CapabilityCeiling) =>  true,
                maxLevel: (_actorRoles: ActorRole[], _obj?: CapabilityCeiling) =>  true,
                regions: (_actorRoles: ActorRole[], _obj?: CapabilityCeiling) =>  true,
            },
        },
    );
}

export function NewCanWriteCapabilityCeiling<T = CapabilityCeiling>(canAccessObj: ActorCanAccessFunc<T>): canAccessCapabilityCeiling<T> {
    return Object.assign(
        function (actorRoles: ActorRole[], obj?: T) {
            return canAccessObj(actorRoles, obj);
        },
        {
            field: {
                label: (_actorRoles: ActorRole[], _obj?: CapabilityCeiling) =>  true,
                maxLevel: (_actorRoles: ActorRole[], _obj?: CapabilityCeiling) =>  true,
                regions: (_actorRoles: ActorRole[], _obj?: CapabilityCeiling) =>  true,
            },
        },
    );
}

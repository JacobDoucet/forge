// This file is auto-generated. DO NOT EDIT.

import { TenantRecord } from '../model/tenant-record-model';
import { NewCanReadActorTrace, NewCanWriteActorTrace } from './actor-trace-can-access';
import { ActorRole } from '../model/actor-role-model';
import { ActorCanAccessFunc } from './actor';

type canAccessTenantRecord<T = TenantRecord> = ActorCanAccessFunc<T> & {
    field: {
        id: ActorCanAccessFunc<TenantRecord>; 
        created: ReturnType<typeof NewCanReadActorTrace<TenantRecord>>,
        name: ActorCanAccessFunc<TenantRecord>;
        tenantId: ActorCanAccessFunc<TenantRecord>; 
        updated: ReturnType<typeof NewCanReadActorTrace<TenantRecord>>, 
        updatedByUser: ReturnType<typeof NewCanReadActorTrace<TenantRecord>>,
    }
};

const getAbacTenantId = (obj: TenantRecord) => obj.tenantId;

export const canReadTenantRecord = NewCanReadTenantRecord(
    (actorRoles: ActorRole[], obj?: TenantRecord) => {
        for (const actorRole of actorRoles) {
            switch(actorRole.role) {
            case 'Super':
                return true;
            case 'TenantMember':
                if (!obj) {
                    return false;
                }
                if (actorRole.tenantId === getAbacTenantId(obj)) {
                    return true;
                }
                return true;
            }
        }
        return false;
    },
);

export const canWriteTenantRecord = NewCanWriteTenantRecord(
    (actorRoles: ActorRole[], obj?: TenantRecord) => {
          for (const actorRole of actorRoles) {
              switch(actorRole.role) {
              case 'Super':
                  return true;
              case 'TenantMember':
                  if (!obj) {
                      return false;
                  }
                  if (actorRole.tenantId !== getAbacTenantId(obj)) {
                      return false;
                  }
                  return true;
              }
          }
          return false;
    },
);

export function NewCanReadTenantRecord<T = TenantRecord>(canAccessObj: ActorCanAccessFunc<T>): canAccessTenantRecord<T> {
    return Object.assign(
        function (actorRoles: ActorRole[], obj?: T) {
            return canAccessObj(actorRoles, obj);
        },
        {
            field: {
                id: (_actorRoles: ActorRole[], _obj?: TenantRecord) =>  true,
                created:  NewCanReadActorTrace( (_actorRoles: ActorRole[], _obj?: TenantRecord) =>  true),
                name: (_actorRoles: ActorRole[], _obj?: TenantRecord) =>  true,
                tenantId: (_actorRoles: ActorRole[], _obj?: TenantRecord) =>  true,
                updated:  NewCanReadActorTrace( (_actorRoles: ActorRole[], _obj?: TenantRecord) =>  true),
                updatedByUser:  NewCanReadActorTrace( (_actorRoles: ActorRole[], _obj?: TenantRecord) =>  true),
            },
        },
    );
}

export function NewCanWriteTenantRecord<T = TenantRecord>(canAccessObj: ActorCanAccessFunc<T>): canAccessTenantRecord<T> {
    return Object.assign(
        function (actorRoles: ActorRole[], obj?: T) {
            return canAccessObj(actorRoles, obj);
        },
        {
            field: {
                id: (_actorRoles: ActorRole[], _obj?: TenantRecord) =>  true,
                created:  NewCanWriteActorTrace( (_actorRoles: ActorRole[], _obj?: TenantRecord) =>  true),
                name: (_actorRoles: ActorRole[], _obj?: TenantRecord) =>  true,
                tenantId: (_actorRoles: ActorRole[], _obj?: TenantRecord) =>  true,
                updated:  NewCanWriteActorTrace( (_actorRoles: ActorRole[], _obj?: TenantRecord) =>  true),
                updatedByUser:  NewCanWriteActorTrace( (_actorRoles: ActorRole[], _obj?: TenantRecord) =>  true),
            },
        },
    );
}

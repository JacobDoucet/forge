// This file is auto-generated. DO NOT EDIT.

import { TaskReservation } from '../model/task-reservation-model';
import { NewCanReadTaskComment, NewCanWriteTaskComment } from './task-comment-can-access';
import { ActorRole } from '../model/actor-role-model';
import { ActorCanAccessFunc } from './actor';

type canAccessTaskReservation<T = TaskReservation> = ActorCanAccessFunc<T> & {
    field: {
        attemptId: ActorCanAccessFunc<TaskReservation>; 
        detail: ReturnType<typeof NewCanReadTaskComment<TaskReservation>>,
    }
};

export const canReadTaskReservation = NewCanReadTaskReservation(
    (actorRoles: ActorRole[], obj?: TaskReservation) => {
        return true;
    },
);

export const canWriteTaskReservation = NewCanWriteTaskReservation(
    (actorRoles: ActorRole[], obj?: TaskReservation) => {
          return true;
    },
);

export function NewCanReadTaskReservation<T = TaskReservation>(canAccessObj: ActorCanAccessFunc<T>): canAccessTaskReservation<T> {
    return Object.assign(
        function (actorRoles: ActorRole[], obj?: T) {
            return canAccessObj(actorRoles, obj);
        },
        {
            field: {
                attemptId: (_actorRoles: ActorRole[], _obj?: TaskReservation) =>  true,
                detail:  NewCanReadTaskComment( (_actorRoles: ActorRole[], _obj?: TaskReservation) =>  true),
            },
        },
    );
}

export function NewCanWriteTaskReservation<T = TaskReservation>(canAccessObj: ActorCanAccessFunc<T>): canAccessTaskReservation<T> {
    return Object.assign(
        function (actorRoles: ActorRole[], obj?: T) {
            return canAccessObj(actorRoles, obj);
        },
        {
            field: {
                attemptId: (_actorRoles: ActorRole[], _obj?: TaskReservation) =>  true,
                detail:  NewCanWriteTaskComment( (_actorRoles: ActorRole[], _obj?: TaskReservation) =>  true),
            },
        },
    );
}
